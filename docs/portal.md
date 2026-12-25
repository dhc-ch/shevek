# Self-service portal

The self-service portal is for people who request automation rather than run it (roadmap M15). A
catalog item publishes a job or workflow template to people with no role on the template: they
fill in the item's form, and Shevek runs the template for them.

## In the admin UI

**Portal** in the navigation has these pages:

- **Catalog items:** the items you can see, filtered by kind, category, template or organization.
  An item's page has its details, its requests, its notifications and its access. **Open in the
  portal** shows the item as its requesters see it.
- **Requests:** the requests for the items you administer, and your own, filtered by item, status,
  kind, team or requester. Each links to its page in the portal and to its job.
- **Deployments:** the deployments of the items you administer, and your own, filtered by item,
  status, owner or team.
- **Catalog quotas:** what each team uses of the items' [quotas](#quotas).
- **Open the portal:** the portal itself ([The portal](#the-portal)).

To publish a template, select **Publish to the portal** on the template's page, or **Publish a
template** in **Catalog items**. Both show only to those with Admin on a template. The form has a
section for each part of the item:

- **The item:** its name, template, description, kind, category, icon and owner team.
- **Questions:** for each question of the template's survey, whether requesters answer it, don't
  see it, or get a fixed answer, which you can show them; its wording, default and choices, and a
  dynamic list's filter ([The item's form](#the-items-form)).
- **Approvals:** the [rules](#approvals), the freeze exception team and the email notification.
- **The deployment,** for an item that creates one: the deployment's name, its teardown, its
  lifetime, [how to connect](#how-to-connect) and its [actions](#day-2-actions). **Kept until
  deleted** keeps each deployment until its owners delete it. **Expires** takes a default or a
  longest lifetime, and the extensions owners can ask for ([Lifetime](#lifetime)).
- **Quotas** and **Step labels.**

When the API refuses the item, each error shows on its field or section, and the form scrolls to
the first one. On the item's **Notifications** tab, **Request changes** attaches the
[request webhooks](#requests-from-another-catalog) and **Expiry reminders** the
[reminders](#lifetime).

## Catalog items

To publish a template, post to `/api/v2/catalog_items/` with these fields:

| Field | What it sets |
|---|---|
| `unified_job_template` | The job or workflow template the item publishes. It must belong to an organization, which becomes the item's. Publishing takes the right to change the template: `JobTemplate Admin`, `WorkflowJobTemplate Admin` or `Organization Admin`; `Execute` isn't enough. A template can have several items. |
| `name`, `description` | The item's name, unique in its organization, and its description. |
| `kind` | `run_once` for a request that runs once, such as a firewall rule; `deployment` for one that creates a deployment that its owners keep. |
| `icon`, `category` | The icon the portal shows, by name (`server`), and the category it lists the item under. |
| `owner_team` | The team of the organization that owns the item. |
| `questions` | What the item makes of the template's survey ([The item's form](#the-items-form)). |
| `max_lifetime_days`, `default_lifetime_days` | For a `deployment` item, the longest a requester can keep the deployment and the lifetime the form proposes, in days. With neither, a deployment is kept until its owners delete it ([Lifetime](#lifetime)). |
| `deployment_name`, `connection`, `actions`, `teardown_template` | For a `deployment` item, what its deployments are named, how to connect to them, their day-2 actions and what deleting one runs ([Deployments](#deployments)). |
| `max_deployments`, `max_requests_per_day`, `over_quota` | The deployments each team can keep at once, the requests it can make in 24 hours, and whether a request over quota is refused or waits for approval ([Quotas](#quotas)). |
| `extension_days`, `max_extensions`, `expiry_waits_for_freeze` | For a `deployment` item, the extensions its deployments' owners can ask for, how many, and whether an expiry waits for a freeze's end ([Lifetime](#lifetime)). |
| `step_labels` | The portal's names for the template's plays, or a workflow's nodes, by their name: `{"Create the VM": "Creating your VM"}` ([The portal](#the-portal)). |

The item's creator gets `CatalogItem Admin` on it. These roles give access to items:

| Role | What it gives |
|---|---|
| `CatalogItem Admin` | Changes and deletes the item, and sees its requests. Changing what runs, the template or the questions, also takes the right to change the template. |
| `CatalogItem Requester` | Requests the item. It gives no role on the template, its inventory, its project or its credentials. |
| `CatalogItem Read` | Sees the item. |
| `Organization CatalogItem Requester` | Requests every item of the organization. |

An item has a version history (`/history/`), readable by those who can change the item, since it
holds the item's fixed answers. The template's `used_by/` lists its items. When the template moves
to another organization, its items move with it; deleting the template deletes them. GitOps declares items as `CatalogItem` ([GitOps](gitops.md#declarations)).

## The item's form

An item's form is a view over the template's survey. It adds no variable, so a request sets only
what the survey asks. `questions` maps survey variables to what the item changes about each:

| Key | What it does |
|---|---|
| `question_name`, `question_description` | Rewords the question. |
| `choices` | Narrows a `multiplechoice` or `multiselect` question to some of its choices. |
| `filter` | Narrows a dynamic list (`choices_from`) with an expression that keeps a choice when true. It reads `value` (the choice), `answers` (the answers so far, by variable) and `user` (the requester's `id`, `username` and `teams`, by name): `value startsWith "web"`. |
| `default` | Sets the question's default. |
| `value` | Fixes the answer: the form doesn't ask the question, and a request that answers it is refused. A password answer is stored encrypted and read back as `$encrypted$`; send `$encrypted$` to keep it. |
| `visible` | With `value`, shows the fixed answer to requesters. A password answer is never shown. |
| `hidden` | Leaves the question to its default. A required question needs a default or a `value`. |

```json
{
  "env": {"question_name": "Stage", "choices": ["dev", "staging"]},
  "token": {"value": "s3cret"},
  "owner": {"value": "platform", "visible": true},
  "target": {"filter": "value != \"db1\""}
}
```

Only those who can change the item see its `questions`. When the template's survey changes so that
the item no longer matches it, a request answers `400` until the item's admins update it.

## Requests

`GET /api/v2/catalog_items/N/request/` returns the form as the requester sees it: the questions
it asks, with the item's changes; the fixed answers it shows; the requester's teams in the item's
organization (`teams`, and `team_required` when they're in several); for a `deployment` item, its
lifetime; and, when the item has [quotas](#quotas), what each of those teams uses of them. `catalog_items/N/survey_choices/?variable=x` lists the choices of a dynamic
question, narrowed by the item's filter, as the item's publisher set them: the requester needs no
role on the inventory or project they come from. `answers` (a JSON object) gives the filter the
answers so far.

To request the item, post to the same URL:

| Field | What it sets |
|---|---|
| `answers` | The answers to the questions the form asks, by variable. An answer to a fixed or hidden question, or to a variable the form doesn't ask, is refused. |
| `team` | The team the request is for: one of the requester's teams in the item's organization. Required when they're in several; with one, that team; with none, no team. |
| `reason` | Why the requester needs it. |
| `lifetime_days` | For a `deployment` item, how long to keep the deployment, up to `max_lifetime_days`. Empty: the item's `default_lifetime_days`. An item that runs once refuses it. |

Shevek then runs the template with the item's answers, the requester as the launcher, and
answers `201` with the request (`/api/v2/catalog_requests/N/`). The request records the item, the
team, the reason, the lifetime, the answers the requester gave (passwords masked), the label
each answer was shown with when it differs from the answer (`answer_labels`, for lists from a
[choice source](surveys.md#choice-sources)), the fixed answers they were shown, its job, and a `status` that follows the job's: `pending`, `running`,
`successful`, `failed` or `canceled`. Its `kind` is `new`; requests on a
[deployment](#deployments) have the deployment's id in `deployment`, and the kind of an action,
`extend` or `delete`.

The requester sees their requests, not the jobs that run them: a request's jobs, the workflow's
nodes included, carry the item's hidden answers, and stay visible to those with a role on the
template. In the requester's activity stream, the job's entry shows only what they answered or
were shown. An item's admins and the organization's auditors see its requests in
`/api/v2/catalog_items/N/requests/` and `/api/v2/catalog_requests/`.

## Approvals

Some requests should wait for someone: a large VM, anything in production. An item's
`approval_rules` hold a request until its approvers approve it. Each rule is an object:

| Key | What it sets |
|---|---|
| `name` | The rule's name, unique in the item. Approvers see it. |
| `condition` | An expression that holds the request when true ([Conditions](#conditions)). Empty: every request. |
| `approvers` | Who approves: `team_admins`, the Team Admins of the team the request is for; `team`, the members of `team`; or `users`, the users that `users_from` names. |
| `team` | With `approvers: team`, a team of the item's organization. |
| `users_from` | With `approvers: users`, an expression that gives usernames or email addresses, matched to Shevek's active users regardless of case: `item("group").owners` for the owners of the group that the requester picked. |
| `required` | How many approvals the rule needs, from 1 (the default) to 20. When the group is smaller, every member must approve. |
| `timeout` | How long the rule waits, in seconds: 7 days by default, at most 90 days, `0` for no limit. A timeout denies the request. |

```json
"approval_rules": [
  {"name": "Large VMs", "condition": "size == \"large\"", "approvers": "team", "team": 12, "required": 2},
  {"name": "Production", "condition": "env == \"prod\"", "approvers": "team_admins"}
]
```

A request that no rule holds runs at once. Otherwise its `status` is `awaiting_approval`, and
each rule whose condition holds gets its own workflow approval, as an event rule's
[approval mode](event-rules.md#approval-mode) does, so the approvals page, its count in the navigation, `/api/v2/workflow_approvals/` and the organization's
approval notifications serve it. The rules wait in parallel: when every one approves, Shevek
runs the request as the requester, who must still be able to request the item (for a request on
a deployment, still own it), and the status follows the job's. The first deny or timeout ends the request: its `status` is `denied`, its
`explanation` says who denied it and why, and its other approvals are canceled. A request that
is approved but can't run, because its item was deleted or its requester lost access, is `failed`
with the reason.

The request's `approvals` lists each approval with its rule, its approvers, the approvals it
needs, its answers and when it expires. An approval's `summary_fields` has the request
(`catalog_request`) and the same details (`request_approval`).

### Conditions

A condition is an [expr](https://expr-lang.org/docs/language-definition) expression. It reads:

- each answer by its variable, as the job gets it: `size > 4`, `env == "prod"`. An unanswered
  question reads as its type's zero value: `0`, `""` or an empty list. Password answers aren't
  readable. The variables are those of the template's survey and of the item's actions'
  surveys: a request for an action answers its own survey.
- `answers`, the same answers by variable, with `nil` for unanswered questions.
- `item("x")`, the item picked in list `x`, as [computed questions](surveys.md#computed-questions-value_from)
  read it.
- `team`, the team the request is for (`id`, `name`), or `nil`.
- `kind`, the kind of request: `new`, the id of a deployment's [action](#day-2-actions),
  `extend` or `delete`. A rule without a condition holds every kind: to hold only new requests,
  use `kind == "new"`.
- `user`, the requester (`id`, `username`, `email`, `teams`), and `request` (`id`,
  `lifetime_days`, `expires_at`). For an [extension](#lifetime), `request.lifetime_days` is the
  days it adds and `request.expires_at` the expiry it gives.

Shevek compiles the conditions when the item is saved. When the template's survey changes so that
a condition no longer compiles or fails at run time, requests answer `400` until the item's
admins update the rule.

### Who approves

Nobody approves their own request, Team Admins and superusers included: Shevek takes the requester
out of each rule's group. When nobody is left, the organization's admins approve instead (the
superusers, if the organization has none), and the approval's `fallback` is `true`.

Each approver answers once, at `/api/v2/workflow_approvals/N/approve/` or `deny/`, with an
optional `comment`. A deny needs a comment. An approval is decided by its first deny, or once it
has the approvals it needs. The organization's admins can answer any waiting request of their
organization, even when they aren't among its approvers: their answer decides the approval at
once. Each answer is recorded in the request's activity stream, with `as_admin` for an admin's.
`can_approve_or_deny` is `false` for the requester and for those who have answered.

### Freezes

When a [maintenance window or change freeze](event-rules.md#maintenance-windows-and-change-freezes) that lists
the item is going on, Shevek refuses its requests with `400`, the window's name and its end
(`window.until`). If the item's `freeze_exception_team` is set, a request waits for an exception
instead: one approval by a member of that team, with the organization's admins as the fallback,
which times out when the window ends. Freezes don't apply to a deployment's
[extensions](#lifetime), which change nothing that they protect.

### Emails

To mail the people concerned, set the item's `notification_template` to an email notification
template of its organization. Shevek uses its server and sender, but not its recipients: it mails
each rule's approvers when a request waits for them, and the requester when the request is
approved, denied, or approved but unable to run. Approvers without an email address get no
mail. To notify a fixed list as well, attach notification templates to the organization's
`notification_templates_approvals`: they are sent as for any workflow approval.

The mails link to the [portal](#the-portal): an approver's to the approval
(`/portal/approvals/N`), the requester's to the request (`/portal/requests/N`). So do the
approval notifications of a catalog request. A link only opens the page, and answering takes a
click there: mail scanners that open links decide nothing.

## Quotas

An item's quotas limit what each team uses of it: `max_deployments`, how many of its deployments
a team keeps at once, and `max_requests_per_day`, how many requests it makes in 24 hours. A
request for no team counts for its requester alone. Empty: no limit.

- **Deployments:** a deployment counts until it's deleted, including when its teardown failed
  (`delete_failed`). A new request counts as well while it waits or runs. A failed provisioning
  creates no deployment, so its place is free again.
- **Requests:** the item's new requests of the last 24 hours count, except the denied ones. Day-2
  actions, extensions and deletions don't count.

Over quota, Shevek refuses the request with `400`, the reason and the usage (`quota`). A request
over its day's quota also says when the next one fits. With the item's `over_quota` set to
`approve`, the request waits instead for one approval by a member of the item's `owner_team`, or
the organization's admins without one, under the rule `Over quota`, with `kind` `quota`. An
approved request goes past the quota, and its deployment counts until it's deleted.

The request form (`GET catalog_items/N/request/`) gives the usage in `quota`: the item's
`max_deployments`, `max_requests_per_day` and `over_quota`, and in `usage`, the `deployments` and
`requests` of each of the requester's teams in the item's organization, or of the requester when
they have none. The item's admins see every team's and user's usage at
`GET /api/v2/catalog_items/N/quota_usage/`, and in the UI under **Portal > Catalog quotas**.

## Deployments

When a request for a `deployment` item succeeds, Shevek records what it provisioned, such as a
VM or a database, as a deployment (`/api/v2/deployments/N/`). Its owners are the requester
(`owner`) and the team the request was for (`team`): each of them sees it, runs its actions,
shows its secrets, hands it over and deletes it. The item's admins and the organization's
auditors see it too; the item's admins also hand it over and delete it, but don't see its
secrets.

| Field | What it holds |
|---|---|
| `name`, `description` | Its name, from the item's `deployment_name`, and a description. Its owners can change both. |
| `catalog_item`, `item_name`, `request` | The item, its name when it was requested, and the request that created it. |
| `owner`, `team` | Its owners. |
| `status` | `active`, `deleting`, `delete_failed` or `deleted`. |
| `outputs` | The outputs of its runs, by name. Secret outputs show as `$encrypted$`. |
| `connection` | How to connect to it ([How to connect](#how-to-connect)). |
| `expires_at`, `extensions` | When it expires, counted from the request by its `lifetime_days`, and how many times it was extended ([Lifetime](#lifetime)). Empty `expires_at`: it is kept for good. |
| `explanation`, `left_behind`, `deleted_at` | Why its teardown failed, what the teardown left, and when it was deleted. |

The outputs are those that the template [declares](workflows.md#typed-outputs) and its playbook
publishes with `set_stats`; for a workflow template, those of its jobs that succeeded, the later
ones winning. Artifacts that no template declares aren't kept, and
[secret outputs](workflows.md#secret-outputs) stay encrypted. `deployments/N/requests/` lists
the requests on the deployment, with their `kind`: the one that created it, its actions and its
deletions. Deployments record no cost.

An item's `deployment_name` is an expression over `answers` (as the request records them),
`outputs`, `request` (`id`) and `item` (the item's name): `answers.name + "-db"`. Empty, or when
it gives nothing, the name is the item's name and the request's id.

### How to connect

An item's `connection` lays out how to connect to its deployments, in order. Each entry is an
object:

| Key | What it sets |
|---|---|
| `label` | What the entry shows, unique in the item. |
| `value` | An [expr](https://expr-lang.org/docs/language-definition) expression that reads each output by name (`host`), all of them as `outputs` (`outputs.host`), and the deployment's `id` and `name` as `deployment`. |
| `copy` | `false` to show the value without a copy button. The default is `true`. |

```json
"connection": [
  {"label": "Host", "value": "host"},
  {"label": "Port", "value": "port", "copy": false},
  {"label": "Password", "value": "db_password"},
  {"label": "Connection string", "value": "\"postgresql://\" + db_user + \":\" + db_password + \"@\" + host + \":\" + string(port) + \"/app\""}
]
```

Without a layout, every output shows under its name, in alphabetical order. An entry that reads a
secret output is secret: the deployment's `connection` shows it as `$encrypted$`, with `secret:
true`. To show it, an owner posts its label to `deployments/N/reveal/` (`{"label": "Password"}`),
which answers with its `value`. Each showing is recorded in the deployment's activity stream, as
`revealed` with the label, and in the server log, never with the value. An entry whose expression
fails shows the `error` instead of a value.

### Day-2 actions

An item's `actions` are what its deployments' owners can run on them after they're made, such as
a restart, a snapshot or a resize. Each action is an object:

| Key | What it sets |
|---|---|
| `id` | Lowercase letters, digits and `_`, starting with a letter, unique in the item: the `kind` of the action's requests. `new`, `extend` and `delete` are taken. |
| `name`, `description` | What the portal shows. |
| `template` | The job or workflow template the action runs, of the item's organization. As for the item's template, publishing it takes the right to change it. |

`GET deployments/N/actions/` lists the actions, with the questions of their templates' surveys. To
run one, post `action` (its id), `answers` and `reason` to the same URL: Shevek answers `201`
with the request. The template runs as the owner who asked, with the deployment's outputs as
variables, secret ones passed as survey passwords are, and the answers over them. Ansible's own
variables (`ansible_*`) among the outputs aren't passed. The request goes through the item's
[rules](#approvals) and freezes as any request does; its `kind` is the action's id, so a rule can
hold some actions only: `kind == "resize" && size == "large"`. When the action succeeds, the
outputs its template declares and its playbook publishes replace the deployment's, such as a
rotated password.

A deployment takes one request at a time: while a request on it waits or runs, another one is
refused with `400`.

### Handing over

To give a deployment to someone else, post `user`, `team` or both to `deployments/N/hand_over/`.
`user` alone changes the owner and keeps the team; `team` alone gives it to the team, with no
owning user. Whoever gets it must be able to request the item: a requester role on the item or
its organization, held by the team or by a team it is in. With the item's `notification_template`
set, the new owner, or the team's members, are mailed a link to it. The activity stream records
the hand-over. When the item has a deployment [quota](#quotas), whoever gets the deployment needs
room in it: the item's admins can hand over past it, its owners can't.

`GET deployments/N/hand_over/` lists who can get it: `users`, the people who hold a requester role
on the item or its organization, apart from its owner (`id`, `username`, `name`), and `teams`, the
organization's teams that can request it (`id`, `name`). Its owners and the item's admins can read
it.

### Deleting

`DELETE /api/v2/deployments/N/` asks for the deployment's deletion and answers `202`. The
deletion is a request of kind `delete`, which goes through the item's rules and freezes. It runs
the item's `teardown_template` with the deployment's outputs, and the deployment's `status` is
`deleting`; without a teardown template, the deployment is deleted at once.

When the teardown succeeds, the status is `deleted`. When it fails or is canceled, the status is
`delete_failed`, with the job's explanation and what the teardown published as `left_behind` (with
`set_stats`, such as a list of what's left), and the owners are mailed. To try again, delete it
again. A deleted deployment stays listed, with `deleted_at`. When the item was deleted, there's no
teardown to run: deleting the deployment marks it deleted at once.

### Lifetime

A requester chooses how long to keep a deployment, up to the item's `max_lifetime_days`; its
`expires_at` counts from the request, as the request's `expires_at` does. A request that gives no
`lifetime_days` gets the item's `default_lifetime_days`. When the item has neither lifetime, such
a request's deployment is kept until its owners delete it, with no `expires_at`; when the item has
only `max_lifetime_days`, the request must give one. An item's
`extension_days` lists the extensions its owners can ask for, in days, such as `[1, 3, 7]`. Its
caps are `max_extensions`, how many extensions a deployment gets (empty: no limit), and
`max_lifetime_days`, which holds for the whole lifetime, extensions included.

`GET deployments/N/extend/` lists each extension with the expiry it gives, why it's refused
(`refused`), or the approvals it would wait for (`approvals`: the rule, its approvers and the
approvals it needs), with the deployment's `extensions` and the latest it can be kept (`until`).
While a request on the deployment waits or runs, every extension is refused until it finishes.
To extend, an owner posts `days` and an optional `reason` to the same URL; Shevek answers
`201` with the request, of kind `extend`. An extension goes through the item's
[rules](#approvals): one that no rule holds applies at once, and one that a rule holds waits for
its approvals. To have extensions longer than 3 days approved, add a rule such as:

```json
{"name": "Long extensions", "condition": "kind == \"extend\" && request.lifetime_days > 3", "approvers": "team_admins"}
```

An extension adds its days to the expiry. An extension past a cap is refused with `400`, and one
that was approved meanwhile fails with the reason. Past the caps, the item's admins set
`expires_at` on the deployment themselves; its owners can't.

Reminders go out 24 hours and 2 hours before expiry, once per expiry: an extension or a new
`expires_at` sends them again. The owners are mailed at their own addresses through the item's
`notification_template`, with a link to the deployment. Each notification template in the item's
`notification_templates_reminders` gets the reminders too: an email template at its own
recipients, a Slack template as the subject, a Teams template as a card with the expiry and a
button to the deployment, and a webhook template as JSON, with `subject`,
`body`, `hours_left` and the `deployment` (`id`, `name`, `url`, `expires_at`, `catalog_item`,
`item_name`, `owner`, `team`). The item's [request webhooks](#requests-from-another-catalog)
get them as `expiring` events.

At expiry, Shevek requests the deployment's deletion itself, with the reason `It expired.` and no
requester. The item's rules don't apply, so the teardown runs at once, inside a maintenance window
or change freeze too. To have it wait for the window's end, set the item's
`expiry_waits_for_freeze`. An extension that still waits for approval is canceled; a request on
the deployment that runs is waited for. When the item was deleted, no teardown can run: the
expired deployment is `delete_failed`, for its admins to delete once what it provisioned is gone.

## The portal

The portal, at `/portal` in the UI, is where requesters find items, request them and follow
their requests. It has its own top bar, without the admin navigation, and fits a phone. A user
whose roles all come with requesting, such as `CatalogItem Requester`, `Organization CatalogItem
Requester`, `Organization Member` or `Team Member`, lands there after signing in, and the admin
pages send them back to it. The others open it from the account menu, and go back through
**Admin view**. `GET /api/v2/portal/` tells the UI which case applies (`request_only`).

The portal's home lists the catalog by category, with a search, and what needs the user
(`needs_you` in `GET /api/v2/portal/`):

- `requests`: their requests that wait or run;
- `deployments`: the deployments they own, or their teams own, that expire within 3 days;
- `approvals`: how many requests wait for their approval.

An item in a maintenance window or change freeze shows it, and when it ends, from its
`summary_fields.freeze` (`id`, `name`, `kind`, `until`).

To brand the portal, set the organization's **Portal title** and **Portal logo** in its form. In
the API, they're `portal_title`, at most 128 characters, and `portal_logo`, an image as a `data:`
URL (`data:image/png;base64,...`) in PNG, JPEG, WebP or SVG of at most 64 KB. The portal takes them from the first organization, by id, that the user sees
and that sets one; without one, it shows Shevek's.

The request form shows, as the requester answers, the approvals the request will need and why,
the quota left and when the deployment expires. It gets them from
`POST catalog_items/N/preview/`, which takes the body of a request and runs the same checks
without creating it. It answers `approvals` (each rule that holds, with its condition, its
approvers by name, how many approvals it needs and its timeout), `refused` (why the request would
be refused, from a freeze or a quota) and `quota` (the usage). Invalid answers get `400`, as for a
request.

**My requests** shows each request's steps, sent, approval, running and done, and what happens
next: who it waits for and until when, who denied it and their comment, or that it failed, with a
link to request it again with the same answers. `GET catalog_requests/N/progress/` gives the run's
progress:

| Field | What it holds |
|---|---|
| `steps` | The plays of the job, as its events start them, then the plays of the last successful run of the template that haven't started yet. For a workflow, its nodes. Each has its `name`, its `label` from the item's `step_labels` (the name without one), and its `state`: `done`, `running`, `pending`, `failed` or `canceled`. |
| `percent` | `100` once the request succeeded. While it runs, the tasks started so far against the task count of the template's last successful run, at most `99`. Empty without such a run. |
| `job` | The job's `id`, `type` and `status`, and `can_see`: whether the user can see the job. The portal links to the job only then. |

Steps follow plays because Ansible tags don't reach job events. To show a step per stage, give
each stage its own play, and reword the plays in the item's `step_labels`.

**My deployments** lists the [deployments](#deployments) that the user or their teams own, apart
from deleted ones, with when each expires, or that it's being deleted or couldn't be. A
deployment's page shows:

- its lifetime, a cell per day: gone, today, left, and the days that extensions added, at most
  60, the oldest going first. Below it, the item's extensions as buttons, from
  `GET deployments/N/extend/`; one that a rule holds names who approves it;
- how to connect, as the item's `connection` lays it out, with a copy button where the entry
  allows one. A secret shows on demand, through `deployments/N/reveal/`, which records each
  showing;
- its actions, each with its template's survey and an optional reason, and **Hand it over**, to
  one of the teams or people from `GET deployments/N/hand_over/`;
- what happened, from its requests, and who can use it, with **Delete it now**, which asks first;
- when its teardown failed, the reason and what it left (`left_behind`), with **Try deleting it
  again**.

**Approvals** lists the requests waiting for the user's answer, oldest first; the tab shows how
many. Each one shows the rule that holds and its condition, the requester's reason, their answers
with those the condition reads highlighted, the quota the request uses, and what happens if nobody
answers in time. To deny, the approver writes a comment; approving needs none. On a phone, Deny
and Approve stay at the bottom of the screen. The portal reads the approvals from two endpoints:

| Endpoint | What it gives |
|---|---|
| `GET /api/v2/portal/approvals/` | The approvals waiting for the user's answer, oldest first, at most 100: `count` and `results`. |
| `GET /api/v2/portal/approvals/N/` | An approval of a catalog request that the user can see, waiting or settled. |

| Field | What it holds |
|---|---|
| `id`, `status`, `timed_out`, `created`, `expires` | The workflow approval, and when it times out. |
| `kind`, `rule`, `condition`, `approvers`, `fallback`, `required`, `approved`, `answers` | Why it waits and who answered, as in the request's [`approvals`](#approvals). |
| `can_answer`, `cannot_answer`, `own` | Whether the user can answer it, why not, and whether the request is theirs: nobody approves their own. |
| `request` | The request: `id`, `kind`, `status`, `created`, `reason`, `lifetime_days`, `item`, `team`, `requester`, `answers` (each with its survey `question`, in the survey's order), the `action` it runs, and the `deployment` it is about, with its expiry, extensions and `until`. |
| `quota` | For a new deployment of an item with a quota, the usage of the team or user it counts against, this request included. |

## Requests from another catalog

When another catalog, such as ServiceNow, is your users' front door, it requests items through the
API as the portal does, and hears back through webhooks. Shevek has no integration of its own
for it.

The other catalog calls the API as a user of its own, with a personal token (`/api/v2/tokens/`,
`write` scope) sent as `Authorization: Bearer <token>`. Give that user `CatalogItem Requester` on
the items, or `Organization CatalogItem Requester`, and make it a member of the teams it requests
for. Then:

1. To request an item, post its `answers`, `team`, `reason` and `lifetime_days` to
   `catalog_items/N/request/`, as in [Requests](#requests). Keep the request's `id`.
1. To follow it, read `catalog_requests/N/`: its `status` is `awaiting_approval` or `denied`
   while its [approvals](#approvals) decide, then follows its job's. Its `explanation` says why it
   was denied, or why it couldn't start.
1. Once a `deployment` item's request is `successful`, read the deployment, `deployments/N/`, from
   the request's `deployment`: its `outputs` and `connection`. Secret outputs show as
   `$encrypted$`; the owner shows one through `deployments/N/reveal/`, which records each
   showing.

The deployment belongs to the user that requested it, and to the request's team. To give it to
someone else, post `{"user": N}` or `{"team": N}` to `deployments/N/hand_over/`.

Rather than read the request again and again, link a webhook notification template to the item.
Post `{"id": N}` to `catalog_items/N/notification_templates_requests/`, as for the
[reminders](#deployments). Each change of a request's state then sends one of these events:

| Event | When |
|---|---|
| `waiting` | The request waits for approval. |
| `approved` | Its approvals are all given. A request that needs none sends no event until it runs. |
| `denied` | An approver denied it, or nobody answered in time. |
| `running` | Its job started. |
| `ready` | A new deployment is ready: its request succeeded and the deployment exists, with its outputs. |
| `done` | Any other request succeeded: an item that runs once, an extension or an action. |
| `failed` | Its job failed, or it couldn't start. |
| `canceled` | Its job was canceled, or an extension that waited was canceled when the deployment expired. |
| `expiring` | The deployment expires within 24 hours, then within 2 hours, with `hours_left`. |
| `deleted` | A deletion succeeded: the teardown ran. |

The webhook gets a JSON body:

| Field | What it holds |
|---|---|
| `event` | The event, from the table above. |
| `time` | When the request changed state. |
| `request` | The request: `id`, `url` (its page in the portal), `kind`, `status` at that time, `catalog_item`, `item_name`, `requester` and `team` by name, `reason`, `explanation`, `lifetime_days`, `created` and `deployment` (its id). |
| `deployment` | Empty unless the request is about a deployment: its `id`, `name`, `url`, `status`, `expires_at`, `catalog_item`, `item_name`, `owner`, `team`, `outputs` and `connection` as it is now, secrets masked. |

A request's events go out in order, within a few seconds of the change: Shevek records each
change with the change itself, and its leader sends them. An email template linked the same way
gets the event as text, with a link to the request. A delivery that fails for a reason that may
pass, such as a 503, is retried ([Delivery and retries](notifications.md#delivery-and-retries)) and holds back
the template's later events until it is sent or fails, so that they stay in order. A retry after
a timeout may send an event twice: the request's `id`, the `event` and the `time` identify it. A
delivery that fails for good shows as a failed notification in `/api/v2/notifications/`, and the
other catalog catches up by reading the request.

For example, to make a PostgreSQL database a ServiceNow catalog item, with Shevek's item 4 asking
for `name` and `size`:

1. In ServiceNow, create the catalog item with the variables `name`, `size` and `lifetime_days`,
   and a field on the requested item (`sc_req_item`) for Shevek's request, such as
   `u_shevek_request`.
1. In its flow, add a REST step that posts the request to Shevek, with the token in an
   `Authorization: Bearer` header and the item's variables in place of `${...}`, and saves the
   `id` of the answer in `u_shevek_request`:

   ```http
   POST https://shevek.example.com/api/v2/catalog_items/4/request/
   Content-Type: application/json

   {"answers": {"name": "${name}", "size": "${size}"}, "lifetime_days": ${lifetime_days}, "reason": "${number}: ${short_description}"}
   ```

1. In ServiceNow, add a Scripted REST API resource, `POST /api/x_acme/shevek/event`, that
   updates the requested item from each event:

   ```javascript
   (function process(request, response) {
     var event = request.body.data;
     var ritm = new GlideRecord('sc_req_item');
     if (!ritm.get('u_shevek_request', String(event.request.id))) {
       response.setStatus(404);
       return;
     }
     ritm.work_notes = 'shevek: ' + event.event + (event.request.explanation ? ': ' + event.request.explanation : '');
     if (event.event == 'ready') {
       ritm.work_notes += '\nHost: ' + event.deployment.outputs.host;
       ritm.state = 3; // Closed Complete
     } else if (event.event == 'denied' || event.event == 'failed') {
       ritm.state = 4; // Closed Incomplete
     }
     ritm.update();
     response.setStatus(204);
   })(request, response);
   ```

1. In Shevek, create a webhook template for that resource, with the user and password of a
   ServiceNow integration user, and link it to the item:

   ```sh
   curl -X POST https://shevek.example.com/api/v2/notification_templates/ \
     -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
     -d '{"name": "ServiceNow", "organization": 1, "notification_type": "webhook",
          "notification_configuration": {"url": "https://acme.service-now.com/api/x_acme/shevek/event",
            "http_method": "POST", "headers": {}, "username": "shevek", "password": "'"$SN_PASSWORD"'"}}'
   curl -X POST https://shevek.example.com/api/v2/catalog_items/4/notification_templates_requests/ \
     -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"id": 12}'
   ```

   `12` is the template's `id` from the first answer.

The requested item then shows each step in its work notes, and closes when the database is ready
or the request is denied or fails.
