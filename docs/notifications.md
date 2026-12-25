# Notifications

What Shevek adds to the notifications AWX has: Slack threads, Microsoft Teams, notifications when a result changes, messages that say why a job failed, and retries.

## Slack notifications

A Slack notification template posts to Slack channels with a bot token, as AWX's does:

1. **Make a Slack app** for the workspace, give its bot the `chat:write` scope, install it,
   and copy the bot token (`xoxb-...`). Invite the bot to each channel it posts to
   (`/invite @<bot>`): a channel the bot isn't in fails with `not_in_channel`.
2. **Create the template** (Notifications, **New notification**, type Slack), or through the
   API with the `slack` type:

   ```json
   {"name": "ops-slack", "organization": 1, "notification_type": "slack",
    "notification_configuration": {"token": "xoxb-...", "channels": ["#ops", "#deploys, 1700000000.000100"], "hex_color": "#36a64f"}}
   ```

   - `channels`: one entry per channel, `#name` or a channel ID. `#name, <message ts>` posts
     in the thread of that message: copy its link in Slack, and the ts is the number after
     `/p`, with a dot before its last 6 digits.
   - `hex_color`, optional: `#RGB` or `#RRGGBB` sends the message as an attachment with a
     color bar. Another value is kept and, as in AWX, sends the message without a color.
   - The token is stored encrypted and reads back as `$encrypted$`; send `$encrypted$` to keep
     it.
3. **Send a test** (**Send test**, or `POST notification_templates/N/test/`), then attach the
   template to job templates, workflows, projects, inventory sources or organizations.

A Slack message is the template's message (the subject of an email): AWX's defaults, such as
`{{ job_friendly_name }} #{{ job.id }} '{{ job.name }}' {{ job.status }}: {{ url }}`, or the
custom `messages`, which have no body. Each channel gets its own `chat.postMessage`. A channel
Slack refuses fails the notification with Slack's error, such as `channel_not_found` or
`invalid_auth`, under the template's **Deliveries**. Unlike AWX, which stops at that channel, the
other channels still get the message. A channel Slack throttles (`ratelimited`) is retried
([Delivery and retries](#delivery-and-retries)), without posting again to the channels that got
the message.

Shevek calls `https://slack.com/api/` directly: behind an egress proxy, set `HTTPS_PROXY` for the
server, or let the server reach `slack.com` on port 443.

### One thread per failure

A template that keeps failing posts the same message each time. To keep its failures in one
thread per channel, set `thread_failures` (in the UI, **One thread per failure**):

```json
"notification_configuration": {"token": "xoxb-...", "channels": ["#ops", "#dev"], "thread_failures": true}
```

- **The first failure** of a template after a success posts to each channel, which starts a
  thread there.
- **The template's later failures** reply in that thread, as do its `first_error` and `slow`
  notifications.
- **The run that recovers** replies in the thread, and Shevek edits the thread's first message
  to add `Recovered by Job #N: <url>` (`chat.update`, which the `chat:write` scope allows). The
  next failure starts a new thread.
- **Successes** go to the channel, outside any thread.

Each template has its own threads: a job template, a workflow, a project or an inventory source,
per notification template and channel. A recovery ends the thread even when the notification
template isn't attached for successes: it then replies with the `recovered` message. A sliced
job counts as one run, and approvals aren't threaded. A channel given as `#name, <ts>` keeps its
own thread. Email and Teams aren't threaded. AWX has no such option: its clients don't show
`thread_failures`.

## Teams notifications

AWX has no Microsoft Teams type, so Shevek adds its own, `teams`: it posts an Adaptive Card to a
Teams workflow, which posts the card in its channel.

1. **Make the workflow.** In Teams, open the channel's **⋯** menu, then **Workflows**, and pick
   **Send webhook alerts to a channel** (earlier **Post to a channel when a webhook request is
   received**). Pick the team and the channel, save, and copy the URL the workflow shows. Its
   signature (`sig=`) lets anyone who has the URL post to the channel: Shevek sends no other
   credential, so leave the trigger open to anyone with the URL.
2. **Create the template** (Notifications, **New notification**, type Microsoft Teams), or
   through the API with the `teams` type:

   ```json
   {"name": "ops-teams", "organization": 1, "notification_type": "teams",
    "notification_configuration": {"url": "https://.../workflows/.../triggers/manual/paths/invoke?api-version=1&sp=...&sv=1.0&sig=..."}}
   ```

   The URL is stored encrypted and reads back as `$encrypted$`; send `$encrypted$` to keep it.
3. **Send a test** (**Send test**, or `POST notification_templates/N/test/`), then attach the
   template to job templates, workflows, projects, inventory sources or organizations.

The card's title is the message: AWX's default messages, as for Slack, or the custom
`messages`, which have no body. Under the title, a job's card shows its status, template,
launcher, start, end and elapsed time, with an **Open the job** button. The title is green for a
successful job and red for a failed one. An approval's card shows its status, the approval and
the workflow. Its button opens **Approvals** while the approval waits, and the workflow job once
it is decided; a portal request's approval opens in the portal. Teams reads basic Markdown in
the card's text.

A failed job's card also names the failed task, its play, the hosts it failed on, the error and
the task's file and line ([Why it failed, in the message](#why-it-failed-in-the-message)).

An answer other than 2xx fails the notification with Teams' status and message, such as
`Teams answered 404 Not Found: WorkflowNotFound: ...`, under the template's **Deliveries**. A
workflow that was turned off or deleted answers this way. A 429 or 5xx answer is retried
([Delivery and retries](#delivery-and-retries)). Teams takes cards of up to 28 KB, and throttles a
workflow that gets more than 4 posts a second.

AWX's clients see one more `notification_type` choice, `teams`. The `awx` CLI reads the choices
from Shevek, so it creates Teams templates. The `awx.awx` collection's
`notification_template` module checks the type against its own list, so it can't manage them:
use the API, the UI or the CLI. A GitOps declaration would keep the URL in Git in clear.

## Notify when a result changes

AWX sends a template's error notifications on every failure: a template that fails each night
sends the same message each night, and nothing says when it works again. Shevek adds three
events of its own, which you attach as you attach AWX's:

| Event | Fires on |
| --- | --- |
| `first_error` | A failure after a success. |
| `recovered` | A success after a failure. |
| `slow` | A run that takes more than twice the median time of the template's last 10 successful runs, once the template has 5. |

Each event compares a run with the same template's earlier runs, whatever launched them: a
user, a schedule, a workflow or a webhook. It fires when the result changes, not on the later
runs that keep it. A template that fails three nights in a row sends one `first_error`, and the
next success sends one `recovered`. A slow run sends `slow`, and a later run sends it again only
after a run that wasn't slow. `failed` and `error` both count as a failure.

- **Canceled runs don't count:** they fire none of these events, and the next run compares with
  the run before them.
- **A template's first run** has nothing to compare with. A run without a template, such as an
  ad hoc command, fires none of these events.
- **A sliced job** counts as one run: its workflow job, not its slices.

To attach a notification template in the UI, open the **Notifications** tab of a job template,
workflow, project, inventory source or organization: the **First failure**, **Recovered** and
**Slow** columns follow AWX's events. Through the API, post `{"id": N}` to the object's
`notification_templates_first_error/`, `notification_templates_recovered/` or
`notification_templates_slow/`, as to `notification_templates_error/`, and
`{"id": N, "disassociate": true}` to detach it. As for AWX's events, a project's and an
organization's notification templates fire for the runs of the templates that use them, each
run compared with its own template's runs.

The default messages say what changed:

| Event | Default message |
| --- | --- |
| `first_error` | `{{ job_friendly_name }} #{{ job.id }} '{{ job.name }}' {{ job.status }} after a success{% if failure.task %}, at task '{{ failure.task }}' on {{ failure.host_count }} {% if failure.host_count == 1 %}host{% else %}hosts{% endif %}{% endif %}: {{ url }}` |
| `recovered` | `{{ job_friendly_name }} #{{ job.id }} '{{ job.name }}' {{ job.status }} after a failure: {{ url }}` |
| `slow` | `{{ job_friendly_name }} #{{ job.id }} '{{ job.name }}' took {{ job.elapsed }} s, more than twice its median of {{ median_elapsed }} s: {{ url }}` |

Custom messages go under the same keys in `messages`, as for AWX's events, for example
`{"slow": {"message": "{{ job.name }} is slow", "body": null}}`. The `slow` messages also have
`median_elapsed`, the median in seconds. An email's body and a webhook's body are those of AWX's
events. A Teams card for `slow` has an orange title, and the median after the elapsed time.

AWX's clients see only AWX's events. The `awx` CLI's options and the `awx.awx` collection's
modules name AWX's four events, and `awx export` skips the other links, so an export leaves them
out. The links still appear in each object's `related`.

## Why it failed, in the message

A failed job's notifications can say which task failed, on which hosts and why, so that the
message is enough to start. Messages have a `failure` object:

| Variable | What it holds |
| --- | --- |
| `failure.task` | The name of the first task that failed. |
| `failure.play` | Its play. |
| `failure.hosts` | The hosts that task failed on, in the order they failed, separated by commas: 10 at most, then `and N more`. |
| `failure.host_count` | How many hosts it failed on. |
| `failure.message` | The first host's error: the module's `msg`, or else its `stderr`, its `reason` or its output, cut to 600 characters. |
| `failure.path` | The task's file and line in the project, such as `roles/web/tasks/main.yml:12`. |

The failed task is the one the job's page shows under **Why it failed**: the first task that
failed or found a host unreachable, ignored errors aside. Shevek reads it from the job's stored
events, so the message masks secrets as the job's output does: survey passwords and credential
secrets show as `$encrypted$`. When no task failed, the values are empty and
`failure.host_count` is 0: a job that succeeded, a playbook that doesn't parse, or a workflow
job, whose failures are its nodes'. To leave the part out then, test `{% if failure.task %}`.

For example, a Slack template's custom `error` message:

```json
{"error": {"message": "{{ job.name }} failed{% if failure.task %} at '{{ failure.task }}' on {{ failure.hosts }}: {{ failure.message }}{% endif %} {{ url }}", "body": null}}
```

sends `deploy-web failed at 'Install packages' on web2, web3: No package nginx-2 available.
https://shevek.example.com/jobs/412`.

Where it shows without a custom message:

- **`first_error`'s default message** names the task and the number of hosts:
  `Job #412 'deploy-web' failed after a success, at task 'Install packages' on 2 hosts: <url>`.
- **A Teams card** for a failed job adds **Failed task**, **Play**, **Failed on**, **Error** and
  **Task path** under its facts.
- **AWX's events** keep AWX's default messages, and emails and webhooks keep AWX's bodies: add
  the variables to their custom messages.

## Delivery and retries

Shevek retries a notification that failed for a reason that may pass:

- a network error, such as a refused connection or a timeout, but not a certificate that isn't
  trusted or a host name that doesn't exist;
- an HTTP 429 or 5xx answer from a webhook, Slack or Teams, after `Retry-After` when the answer
  has one, up to 5 minutes;
- Slack's `ratelimited`, `service_unavailable`, `request_timeout` and `internal_error`;
- an SMTP server's 4xx answer.

It tries 3 more times, after 5, 15 and 40 seconds. Another error, such as a 401, a 404 or Slack's
`channel_not_found`, fails the notification at once. A retry after a timeout may send a
notification twice, when the receiver got it but its answer didn't arrive.

While it retries, the notification stays `pending`, with the last error in `error`, and
`attempts` (Shevek's) counts its tries. The template's **Deliveries** shows **Retrying after try
N**, then **Delivered after N tries** or **Failed after N tries**. Each notification also has
`event` (Shevek's): the event that sent it, such as `error` or `first_error`, empty for a test or
an approval. When a server stops while it sends a notification, the leader sends it a minute
later; one still pending after a day fails with `Not sent: the server stopped while sending it.`

To send a failed notification again, use **Resend** in the template's **Deliveries**, or:

```sh
curl -X POST https://shevek.example.com/api/v2/notifications/41/resend/ -H "Authorization: Bearer $TOKEN"
```

This needs change on the notification template. It sends a new notification with the same
subject and body and answers `202` with its id, `{"notification": 57}`; a notification that
didn't fail answers `400`. A Slack notification sent again skips the channels that got it.

A notification template whose last 3 sends failed is marked failing, with the last error: in the
**Notifications** list, on its page, and in the **Notifications** tabs where you attach it.
Through the API, its `summary_fields.failing` holds `failures`, the number of failed sends since
the last success, `error`, the last one's, and `since`, when the first of them was made; it is
`null` otherwise. The next successful send clears it.
