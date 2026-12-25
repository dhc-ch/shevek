# Event rules

An event rule reads the events of one or more streams, and acts on the events its filter holds
for: it launches a job or workflow template, sends a notification, posts an event to another
stream, or records a message in its decision log. To create one, post to
`/api/v2/event_rules/` with these fields, or import a rulebook of ansible-rulebook (see
[Importing rulebooks](rulebooks.md#importing-rulebooks)):

| Field | What it sets |
|---|---|
| `organization`, `name` | The rule's organization, and a name unique in it. Organization admins manage the organization's rules; the roles `EventRule Admin`, `EventRule Automate`, `EventRule Approve` and `EventRule Read` give one rule (see [Modes](#modes)). |
| `streams` | The IDs of the streams the rule reads, at most 20. |
| `filter` | A [CEL](https://cel.dev) condition on `event`, such as `event.type == "alert.firing"`. |
| `key` | A CEL expression that gives a string, such as `event.data.labels.instance`. The throttle, the pattern and the circuit breaker count events by key. Empty: one key for all events. |
| `throttle`, `throttle_window` | `once_within` or `once_after`, and the window in seconds (at most 7 days). Empty: the rule acts on every event. A rule with a pattern takes no throttle. |
| `pattern`, `pattern_window` | `count`, `all`, `sequence` or `absence`, and its window in seconds (at most 7 days): see [Patterns](#patterns). Empty: no pattern. |
| `conditions` | For `all`, `sequence` and `absence`: CEL conditions on `event`, 2 to 10, exactly 2 for `absence`. |
| `pattern_count` | For `count`: how many events, 2 to 1,000. |
| `action` | `launch` (the default), `notify`, `post_event` or `log`. |
| `unified_job_template`, `extra_vars`, `limit` | For `launch`: the job or workflow template; each variable's name and the CEL expression of its value; a CEL expression that gives the limit. |
| `retries`, `retry_delay` | For `launch`: how many times the rule launches a failed job again, at most 10, and how many seconds after the job ended, at most 3,600. |
| `post_artifacts`, `artifacts_stream` | For `launch`: `event` or `fact` posts the artifacts of each job (its `set_stats`) once the job ends, to `artifacts_stream` (the rule's first stream by default). Empty: the rule posts nothing. |
| `notification_template`, `message` | For `notify`: the notification template, and a CEL expression that gives the message. For `log`: a CEL expression that gives the message the decision records. |
| `target_stream`, `event_type`, `event_data` | For `post_event`: the stream to post to, which the rule must not read, and CEL expressions that give the event's type and its data (the event's own data by default). |
| `mode` | `shadow` (the default), `approval` or `auto`: see [Modes](#modes). |
| `max_concurrent_runs`, `host_lock`, `max_group_share` | For `launch`: the [blast radius](#blast-radius). |
| `breaker_firings`, `breaker_window`, `breaker_notification_template` | The [circuit breaker](#circuit-breaker). |
| `window_action`, `approval_timeout` | What a [maintenance window](#maintenance-windows-and-change-freezes) does to an action: `hold` (the default) or `approval`; and how long an approval waits, in seconds (one hour by default, `0` for ever). |
| `enabled` | `false` stops the rule. |

The answer's `owner`, `stopped_reason` and `last_fired` are read-only, and so is `rulebook`: the
rulebook whose import made the rule, if one did.

## Expressions

Every expression sees `event`, the event as a CloudEvent's JSON format has it: `id`, `source`,
`type`, `subject`, `time`, `data` and the extensions, such as `traceparent`. An action that
`once_after` or a [pattern](#patterns) fires for several events also sees `events`, all of them
in the order they were received; `event` is the first.

When you save a rule, Shevek compiles each expression and checks its types against the schema
of each stream's 100 latest events, test mode included. A field that the events don't have is
dynamic and passes the check. A whole number is an `int`, a number with a fraction a `double`,
and Alertmanager and Grafana streams know their alerts' fields (`labels` and `annotations` are
maps of strings). A rule with an error is refused with `400`, the error under its field. For
example, `event.data.labels.severity + 1 > 2` is refused, because `severity` is a string.
`GET /api/v2/event_streams/N/schema/` shows the schema that a stream's rules are checked
against.

An expression that fails on an event, such as one that reads a field the event doesn't have,
doesn't match it. Each evaluation is limited in cost and to one second.

## Writing a rule against real events

**Events, Event rules** in the navigation lists the rules you can see. **New rule** opens the
editor; on a stream's page or an event's, **New rule** and **Write a rule** open it with the
stream chosen. To write a rule against a stream's events:

1. Send the stream some events, in test mode if no rule must act on them yet.
1. In the editor, choose the streams. Completion and type checks come from their latest events,
   test mode's included: type a dot after `event` or one of its fields for the fields the events
   have, with their types, or press **Ctrl+Space**.
1. Write the filter. Each type error shows under its expression as you type, with its line and
   column; select the position to move the cursor there.
1. Read the pane **On the latest events**: it runs the draft on the streams' 20 latest events
   and shows which match, with their key and what the action would get. For an event that
   doesn't match, it marks the part of the filter that failed and shows its values.
1. Set the key, the throttle or the [pattern](#patterns) and its conditions, the action and its
   variables, the mode and the guardrails. Each event in the pane shows the conditions it
   matches. Under a launch's variables, the preview shows what the template would get from the
   latest matching event.
1. Optional: to see what the draft would have done over a longer period, select **Backtest the
   draft…** (see [Backtests](#backtests)).
1. Save. A new rule starts in `shadow` mode: see
   [Moving a rule from shadow to auto](#moving-a-rule-from-shadow-to-auto).

A rule's page shows its settings, its patterns' open windows, its circuit breakers, which you can
reset there, and its recent decisions. Its **Decisions** tab lists every [decision](#decisions), and its
**Backtest** tab runs a [backtest](#backtests) of the saved rule.

The editor checks a draft with `POST /api/v2/event_rules/check/`. It takes the rule's
`streams`, `action`, `filter`, `key`, `pattern`, `conditions`, `extra_vars`, `limit`, `message`,
`event_type` and `event_data`, and `events`, the number of latest events to run the draft on: 20
by default, at most 100. It saves nothing and acts on nothing; throttles, patterns' windows and
guardrails are a backtest's. The answer has:

| Field | What it holds |
|---|---|
| `errors` | Each expression's errors, by field: `filter`, `key`, `limit`, `message`, `event_type`, `event_data`, `extra_vars.<name>` for a variable, and `conditions.<i>` for a condition, from 0. |
| `schema_events` | How many events the schema was built from. |
| `checked`, `matched` | How many events the draft ran on, and how many it matched. |
| `truncated` | `true` when the check stopped at its 10-second limit. |
| `events` | Each event checked, newest first: its `stream`, `sequence`, `event_id`, `event_type`, `received` and `test_mode`; whether it `matched`; for a miss, the `reason` and the failed part in `filter`, as a [decision](#decisions) has them; with conditions, the `conditions` it matches, from 0, and an event that matches none doesn't match; for a match, the `key` and the `action`'s values, or `key_error` and `action_errors`. |

With a filter that doesn't compile, the check runs nothing and answers the errors alone. To
check a draft, you need to see its streams; otherwise Shevek refuses with `403`.

## Throttles

- **`once_within`** acts on a key's first event, then holds back the key's events until
  `throttle_window` seconds after that one.
- **`once_after`** opens a window on the first event. When the window ends, the rule acts
  once, for the first event of each key that the window collected.

Both follow ansible-rulebook's `throttle`. The window counts from the time each event was
received.

## Patterns

A pattern makes a rule wait, for each key, for several events within `pattern_window` seconds,
and then act once for all of them: the action sees the first as `event`, and all of them, in the
order they were received, as `events`. An event must pass the filter first; `conditions` then
say which part of the pattern it is. In these examples, the events carry their host in
`data.host`, or are Alertmanager alerts:

- **`count`** fires when a key has `pattern_count` events within the window. The window
  slides: an event leaves it `pattern_window` seconds after it was received, and its decision
  becomes `expired`. After firing, the key counts again from zero. Restart a host after 3 OOM
  kills within 10 minutes:

  ```json
  {"filter": "event.type == \"oom.kill\"", "key": "event.data.host",
   "pattern": "count", "pattern_count": 3, "pattern_window": 600}
  ```

- **`all`** fires when the key's window holds an event of each condition, in any order. An
  event can match several conditions. Act when both the disk and the CPU of a host alert within
  5 minutes:

  ```json
  {"filter": "event.type.startsWith(\"alert.\")", "key": "event.data.host", "pattern": "all",
   "conditions": ["event.type == \"alert.disk\"", "event.type == \"alert.cpu\""], "pattern_window": 300}
  ```

- **`sequence`** fires when events of each condition come in order, the last within the window
  of the first. An event that matches a step whose step before it hasn't come is `ignored`. Act
  when a deploy is followed by an error spike and then by a health check failure, within 15
  minutes:

  ```json
  {"filter": "true", "key": "event.data.host", "pattern": "sequence", "pattern_window": 900,
   "conditions": ["event.type == \"deploy.done\"", "event.type == \"errors.spike\"", "event.type == \"health.failed\""]}
  ```

- **`absence`** waits after an event of the first condition for an event of the second. If none
  comes within the window, the rule fires when the window ends, from a timer, with the events
  of the first condition that came in the meantime. An event of the second condition clears
  the window: its decision and the waiting ones are `cleared`, and the rule doesn't fire. An
  event of the second condition with nothing waiting is `ignored`. Escalate an alert that isn't
  resolved within 15 minutes:

  ```json
  {"filter": "event.data.labels.alertname == \"ServiceDown\"", "key": "event.data.labels.instance",
   "pattern": "absence", "pattern_window": 900,
   "conditions": ["event.type == \"alert.firing\"", "event.type == \"alert.resolved\""]}
  ```

An event that passes the filter and matches none of the conditions is `not_matched`, with each
condition's failed part in `details.conditions`. An event that joins a window is `waiting`, and
its reason says how far the window got, such as `2 of 3 events within the window: waiting for 1
more before 2026-11-16T08:10:00Z.` When the window fires, its events' decisions get the
action's outcome. Only one of them counts toward the [circuit breaker](#circuit-breaker): a
window that fires is one firing. A key's window holds 1,000 events at most; past that, an event
is `deduplicated`.

Windows count by the time Shevek received each event, not by the event's `time`, which a
sender sets and can get wrong; the filter and the conditions can still read `event.time`. An
event is late when it was received more than `pattern_window` seconds before the newest event of
its key that the rule decided: this happens when the rule reads several streams and one of them
is decided behind the others. A late event is `expired` at once, and counts for nothing.

The windows are rows in PostgreSQL, locked for each event and committed with the decisions, so
a restart or a failover keeps them, and two streams that send the same key to a rule share its
window. Each node's engine checks the windows that end every second, and fires or expires them,
but only once the rules have decided every event of the rule's streams received before the end,
so a backlog decides before the timer. In `shadow` mode, the rule keeps its windows apart from
the ones of the other modes, and its decisions are `shadow`; the guardrails, the mode and
`window_action` apply when a window fires, as for any action. A change of mode, of the pattern,
its conditions or its window, or of the key, drops the open windows, as does disabling the rule:
their decisions are `dropped`.

`GET /api/v2/event_rules/N/patterns/` lists the rule's open windows, the next to end first, and
`/api/v2/event_rule_patterns/` those of every rule you can see. Each has its `key`, whether it
is the `shadow` mode's, when it `opened`, its `clock` (the latest event it saw), its `deadline`
(when it next changes with time alone), its `events` (each one's `decision`, `stream`,
`sequence` and `received`) and its `progress` (`kind`, `events`, `seen` of `needed`, the
`conditions` an `all` window holds, and `until`). The management job **Cleanup Event Streams**
removes a window still there a day after its deadline, such as one of a stopped rule, and drops
its decisions.

## Actions

- **`launch`** launches the template as the rule's owner, with `launch_type` `manual`, as a
  user does. The template must prompt for what the rule sets: variables by
  `ask_variables_on_launch` or its survey, the limit by `ask_limit_on_launch`. Variables
  named `ansible_*` are refused unless `ALLOW_ANSIBLE_VARS_AT_LAUNCH` is on. The job's
  `summary_fields.event_rule` names the rule, and `summary_fields.stream_event` the event: its
  `stream`, `sequence`, `id`, `source`, `type` and `subject`, and how many `events` the action
  fired for. `GET /api/v2/jobs/?event_rule=N` lists the jobs of rule N.
- **`notify`** sends a notification with the template. A `webhook` posts the message when it is
  an object, and otherwise the rule, the event and the message (`message`). An `email` has the
  message as its subject and body. `slack` posts a text message as it is, and `teams` as its
  card's title; otherwise both post `Event rule <name>: <type>`.
- **`post_event`** posts an event to the target stream, with the ID
  `rule-<rule>-<stream>-<sequence>` and the source `/api/v2/event_rules/<rule>/`. Other rules
  can read it. The extension `shevekdepth` counts the rules an event went through: past 8,
  the rule refuses to post, so rules that post to each other don't loop.
- **`log`** records the message in the decision, with the outcome `logged`: its `reason` holds
  the first 1,000 characters, and `details.message` the whole message.

A rule that launches can follow its jobs, as ansible-rulebook's `run_job_template` does. With
`retries`, when a job fails, the rule waits `retry_delay` seconds and launches the template
again with the same prompts, as its owner, up to `retries` times; a job that ends in `error` or
`canceled` isn't launched again. With `post_artifacts`, when a job ends, the rule posts the
job's artifacts as an event of type `post_event` (`event`) or `set_fact` (`fact`), with the ID
`rule-<rule>-job-<job>`, to `artifacts_stream`. Posting takes the right to change that stream.

## Owner and rights

A rule runs as its owner: the user who saved it last, or, for a GitOps source, the user who
last saved the source. To save an enabled rule, the owner must be able to view its streams and
to perform its action: launch the template, change the notification template, or change the
target stream. Otherwise the save is refused with `403` and the reason.

Shevek checks the same rights again before each action. When the owner lost one, the rule
stops: it is disabled, and its `stopped_reason` and the event's decision say why. To restart
the rule, enable it again: you become its owner.

A rule in `auto` mode also takes the `automate` permission on the rule: the `EventRule Automate`
role, or `Organization Admin`. `EventRule Admin` doesn't include it. Because whoever saves an
enabled rule becomes its owner, saving a rule in `auto` mode takes that role too.

## Modes

A rule's `mode` says what it does with an action that its guardrails let through:

| Mode | What the rule does |
|---|---|
| `shadow` | Records what it would have done, and does nothing. New rules start in this mode. |
| `approval` | Asks for a workflow approval of each action, and acts once it is approved. |
| `auto` | Acts. |

To turn a rule off, set `enabled` to `false`. Rules created before Shevek had modes are in
`auto` mode.

In `shadow` mode, the rule applies its filter, throttle and guardrails as in the other modes. Its
decisions have the outcome `shadow`, with the reason ("Shadow mode: the rule would have launched
job template Restart service on web-01.") and, in `details.action`, what it would have done: the
template, the `extra_vars` and the `limit`, the notification's message, or the event it would
have posted. The throttle keys and circuit breakers of `shadow` mode are its own: when you move
the rule to another mode, its shadow decisions don't throttle it or count toward its breaker.

## Moving a rule from shadow to auto

1. Create the rule. It starts in `shadow` mode.
1. Let it see real events, then read its decisions: `GET /api/v2/event_rules/N/decisions/`.
   Check that each `shadow` decision is an action you want, and that `throttled` and `held`
   decisions hold back what you expect. To see what the rule would have done with the events
   the log already holds, run a [backtest](#backtests).
1. Optional: to have a person check each action first, move the rule to `approval` mode:
   `PATCH /api/v2/event_rules/N/` with `{"mode": "approval"}`.
1. When the decisions are right, move the rule to `auto` mode with `{"mode": "auto"}`. You
   need the `EventRule Automate` role on the rule, or `Organization Admin`; otherwise Shevek
   refuses with `403`.

Changing the mode of a rule that holds `once_after` windows drops their events: the rule starts
again from the next event. Moving a rule to `shadow` mode clears its shadow throttle keys and
breakers, so each try starts afresh.

## Approval mode

In `approval` mode, each action creates a workflow approval, as a workflow's approval node does,
and the decision waits with the outcome `awaiting_approval` and the approval's ID in `approval`.
The approval is named after the rule and the action ("Restart on ServiceDown: launch job template
Restart service on web-01"), its description names the event, and its
`summary_fields.event_rule` names the rule. It appears on the approvals page and in the bell, and
the organization's approval notifications tell of it as of a workflow's, with a link to the
approvals page.

People who can approve or deny a rule's approvals:

- Users with the `EventRule Approve` or `EventRule Admin` role on the rule.
- Users with the `Organization Approval` or `Organization Admin` role on its organization.

Those who can view the rule see its approvals. `GET /api/v2/workflow_approvals/?event_rule=N`
lists them. On the approvals page, a rule's approval links to its rule.

Once the approval is decided, the decision takes its outcome:

| Approval | Decision |
|---|---|
| Approved | The rule acts, as its owner, and the decision is `launched`, `notified` or `posted`. Shevek checks the owner's rights and the blast radius again first; it doesn't check the maintenance windows and the breaker again. |
| Denied | `denied`, with who denied it. |
| Timed out after `approval_timeout` seconds | `timed_out`. |
| Canceled, or the rule disabled or moved to `shadow` mode | `canceled`. Shevek cancels the pending approvals of a rule disabled, moved to `shadow` mode or deleted. |

The rule acts once for each approval, even when several nodes run. An action that waits for
approval holds its `once_within` key, and counts toward the circuit breaker, as an action does.

## Guardrails

Before each action, in every mode, Shevek checks the rule's guardrails. A guardrail that holds
an action back gives the decision the outcome `held`, with the guardrail in `guardrail`, the
reason in `reason`, and what it found in `details`. An action held back is dropped: the rule
doesn't try it again later, and it doesn't hold its `once_within` key, so the key's next event
can act.

The guardrails are checked in this order: the circuit breaker, the maintenance windows and
change freezes, then the blast radius.

### Blast radius

These guardrails apply to rules that launch. Each compares hosts by name within an organization:
a host named `web-01` in two inventories of the organization is the same host.

| Field | What it holds back | `guardrail` |
|---|---|---|
| `max_concurrent_runs` | A launch while the rule has this many jobs or workflow jobs that haven't finished. `0`: no limit. | `max_concurrent_runs` |
| `host_lock` | A launch on a host that a job or ad hoc command that hasn't finished runs on, the rule's own included. `details.hosts` lists the hosts, and `details.jobs` the jobs. | `host_lock` |
| `max_group_share` | A launch that would put more than this percentage of the hosts of an inventory group (`all` included) under remediation at once: the launch's hosts and those of the unfinished jobs that rules launched, workflows' jobs included. A group may always have one host under remediation. `0`: no limit. | `group_share` |

The hosts a launch runs on are those of its inventory that its limit selects, as Ansible
resolves a pattern: groups and their children, host names, wildcards, `~` regular expressions,
`&` and `!`. For a workflow, Shevek resolves the inventory and the limit of each job template
node, prompts included. A pattern with a subscript (`web[0:2]`) or a file (`@hosts.txt`) selects
more hosts than Ansible would, never fewer, and `details.hosts_approximate` says so. Disabled
hosts are left out.

### Circuit breaker

When a key fires `breaker_firings` times within `breaker_window` seconds, its circuit breaker
trips: the rule holds back the key's events, with the guardrail `circuit_breaker`, until a person
resets it. A firing is an action that ran, failed, waited for approval, or would have run in
`shadow` mode. A [check](#checking-fixes) that finds the key not fixed, or the action failed,
counts as one more firing: a failed action counts twice. The other keys are not affected. `0`
turns the breaker off.

When the breaker trips, Shevek sends a notification with `breaker_notification_template`. A
`webhook` posts the rule, the `key`, the `firings`, the `window` and the `reset` URL; an `email`
has them in its body. Trips in `shadow` mode don't notify.

To list a rule's breakers, `GET /api/v2/event_rules/N/breakers/`, or
`/api/v2/event_rule_breakers/` for every rule you can see. A tripped breaker has `tripped_at`
and the `firings` that tripped it; a reset one has `reset_at` and `reset_by`. To reset a
breaker, post its key; post no key to reset every breaker of the rule:

```sh
curl -u admin -H 'Content-Type: application/json' https://shevek.example.com/api/v2/event_rules/7/reset_breaker/ -d '{"key": "web-01:9100"}'
```

The answer gives how many breakers were reset. Resetting takes the right to change the rule.
After a reset, the breaker counts the firings from then on.

On the rule's page, **Circuit breakers** lists its tripped breakers, with **Reset** for each and
**Reset all**.

### Maintenance windows and change freezes

A maintenance window or a change freeze is a calendar of periods when rules must not act. Inside
one, a rule's action is held back, with the guardrail `maintenance_window` or `change_freeze`, or,
when the rule's `window_action` is `approval`, it waits for a [workflow
approval](#approval-mode), in any mode but `shadow`. The window time is when Shevek received the
event.

To create one, post to `/api/v2/maintenance_windows/`:

| Field | What it sets |
|---|---|
| `organization`, `name` | The window's organization, and a name unique in it. Organization admins manage the organization's windows; the roles `MaintenanceWindow Admin` and `MaintenanceWindow Read` give one window. |
| `kind` | `maintenance` (the default) or `freeze`. |
| `rrule` | When each period starts: `DTSTART`, `RRULE`, `EXRULE`, `RDATE` and `EXDATE`, as a schedule's `rrule`. Use `EXDATE` to skip a date. |
| `duration` | How long each period lasts, in seconds, from one minute to 90 days. |
| `event_rules` | The IDs of the rules the window covers. |
| `groups` | The IDs of the inventory groups the window covers: a launch on one of their hosts, or of their children's. |
| `catalog_items` | The IDs of the catalog items the window covers: their requests are refused, or wait for an exception ([Freezes](portal.md#freezes)). |
| `enabled` | `false` turns the window off. |

A window covers the rules that it lists, the launches on the hosts of the groups that it lists,
the requests of the catalog items that it lists, or, when it lists none of them, every rule of
its organization. It covers only the rules and items of its own organization. Listing a rule
takes the right to change it, listing a group the right to change its inventory, and listing an
item the right to change the item. Deleting a rule, a group or an item takes it out of the
windows that list it.

The answer's `active` says whether a period is going on, `active_until` when it ends, and
`next_start` when the next one starts. Windows have a version history and `used_by`, and a
GitOps source can declare them (`MaintenanceWindow`, see [GitOps](gitops.md)).

**Events, Maintenance windows** in the navigation lists the windows, whether each is on and when
it starts next. **New window** creates one, with the same calendar editor as schedules.

This change freeze holds back every rule of organization 1 on Saturdays from 22:00 to midnight,
Zurich time, but on 26 December:

```sh
curl -u admin -H 'Content-Type: application/json' https://shevek.example.com/api/v2/maintenance_windows/ -d '{
  "name": "Saturday freeze",
  "organization": 1,
  "kind": "freeze",
  "rrule": "DTSTART;TZID=Europe/Zurich:20261107T220000 RRULE:FREQ=WEEKLY;BYDAY=SA EXDATE;TZID=Europe/Zurich:20261226T220000",
  "duration": 7200
}'
```

## Checking fixes

A rule can check that its action fixed the problem that fired it: it waits for the event that
shows the key resolved, such as the alert resolved, or it runs a check template. Each check
gets an outcome, and the rule gets a success rate.

| Field | What it sets |
|---|---|
| `check` | `event`: wait for a resolving event. `template`: launch `check_template`. Empty, the default: no check. |
| `check_condition` | For `event`: a CEL condition on `event` that a resolving event matches, such as `event.type == "alert.resolved"`. The rule's `key`, evaluated on that event, names the key it resolves. The filter doesn't apply to it. |
| `check_window` | For `event`: the seconds the rule waits for the resolving event once the action finished, 1 at least. For `template`: the seconds it waits before it launches the check template; `0` launches it at once. |
| `check_template` | For `template`: the job or workflow template that checks the fix. |
| `check_notification_template` | Optional: the notification sent when a check finds a key not fixed, or the action failed. |
| `check_approval` | In `auto` mode: once a check finds a key not fixed, the rule's next action on the key waits for an approval, until a check finds the key fixed. |

A notification or a posted event finishes at once; a launch finishes when its job does. Each
action opens one check for each key it ran for: a pattern's action, one for its key.

With `check: event`, the check is `fixed` when an event of the rule's streams that matches
`check_condition` resolves the key after the event that fired the action, while the job runs or
within `check_window` seconds after it finished. Otherwise, the check is `not_fixed`. The rule
looks at each event for the conditions of its open checks before it applies its filter, so a
resolving event that the filter doesn't match still resolves the key. The window ends once the
rule has read the events received before its end: a backlog doesn't make a check miss a
resolving event received in time.

With `check: template`, Shevek launches `check_template` as the rule's owner, `check_window`
seconds after the action finished. For a rule that launches, the check template gets the
action's `extra_vars` and `limit`, so it must prompt for them, as the action's template does.
The job decides: `successful` is `fixed`, `failed` is `not_fixed`, and `error` or `canceled`
gives `error`. A playbook that sets the artifact `fixed` decides by it instead, whatever the
job's status:

```yaml
- name: Ask the service for its health
  ansible.builtin.uri:
    url: "http://{{ inventory_hostname }}/healthz"
  register: health
  failed_when: false
- name: Report the service as not fixed
  ansible.builtin.set_stats:
    data: {fixed: false}
    per_host: false
  when: health.status != 200
```

| Outcome | Meaning |
|---|---|
| `pending` | The check is under way: the action runs, the rule waits for the resolving event, or the check job runs. |
| `fixed` | The resolving event came in time, or the check job succeeded or set `fixed` to `true`. |
| `not_fixed` | No resolving event came in time, or the check job failed or set `fixed` to `false`. |
| `action_failed` | The action failed: the template refused the launch, or the action's job failed or ended in error. |
| `error` | The check couldn't decide: the check job ended in error or was canceled, the check template couldn't launch, or a job was deleted. |
| `canceled` | The action's job was canceled, or the rule was disabled, stopped, or got another `check` before the check ended. |
| `resolved`, `unresolved` | In `shadow` mode: whether the key resolved by itself, with no action. |

In `shadow` mode, the rule only watches: an event check waits `check_window` seconds from the
decision, and a template check doesn't run. Its outcomes, `resolved` and `unresolved`, say how
many keys would have looked fixed with no action. Compare them with the success rate in
`auto` mode before you trust the rule's fixes. Shadow checks don't count toward the success
rate and don't escalate. In `approval` mode, the check starts when the approved action runs.

A check is a row in PostgreSQL: it survives a restart, and the node that holds a stream, or any
node once the check is due, settles it.

### Escalation

When a check finds a key `not_fixed`, or the action failed, outside `shadow` mode:

- Shevek sends `check_notification_template`. A `webhook` posts the `rule`, the `key`, the
  firing `event`, the action's `job`, and the `check` with its `id`, `outcome`, `reason` and
  `url`; an `email` has them in its body.
- With `check_approval`, in `auto` mode, the key's next action waits for a workflow approval,
  as in [approval mode](#approval-mode). Its decision has the guardrail `check_escalation`.
  Once a check finds the key fixed, the rule acts by itself again.
- The check counts as one more firing for the [circuit breaker](#circuit-breaker), and can trip
  it at once.

`escalated` marks the checks that notified or asked for approval.

### Success rate

A rule's `success_rate` is the share of its checks settled in the last
**Days of an event rule's success rate** (`EVENT_RULE_SUCCESS_RATE_DAYS`, 30 by default) that
found the key fixed: `fixed` out of `fixed`, `not_fixed` and `action_failed`. It is `null` when
no check settled in that time. `summary_fields.checks` holds the counts: `checked`, `fixed`,
`not_fixed`, `action_failed`, `errors` (`error` and `canceled`, which the rate leaves out),
`pending`, and the `shadow` checks' `checked`, `resolved` and `resolved_rate`.

`GET /api/v2/event_rules/N/checks/` lists a rule's checks, and `/api/v2/event_rule_checks/` the
checks of every rule you can see. Each check has its `key`, `kind`, `mode`, the firing `event`
and the `decisions` it checks, the `action`'s outcome and `job`, the `check_job`, its `state`
(`acting`, `watching`, `checking` or `settled`), its `outcome` and `reason`, the `deadline`, and
the event that resolved the key in `resolved_by`. A decision names its check in `check` and the
check's outcome in `check_outcome`. A job's `summary_fields.event_rule_checks` lists the checks
it is the action of (`role: action`) or the check job of (`role: check`).

The metric `shevek_event_rule_checks_total{rule, outcome}` counts the checks by outcome on each
node. To graph a rule's success rate across nodes:

```promql
sum by (rule) (increase(shevek_event_rule_checks_total{outcome="fixed"}[7d]))
  / sum by (rule) (increase(shevek_event_rule_checks_total{outcome=~"fixed|not_fixed|action_failed"}[7d]))
```

In the UI, the rule's page shows its success rate and its latest checks, and the list of rules
a column of success rates. The editor's **Check the fix** section sets the check, and its
pane of latest events tags the ones that resolve a key. A decision shows its check's outcome,
and a job page the fix it made or checked.

## Decisions

`GET /api/v2/event_rules/N/decisions/` lists what the rule decided for each event it read, newest
first, and `/api/v2/event_rule_decisions/` the decisions of every rule you can see.
`GET /api/v2/stream_events/N/decisions/` lists the decisions of every rule on one event. Each
decision has the event (`stream`, `sequence`, `event_id`, `event_type`, `received`), the node
that decided, the rule's `mode` then, the `key`, the `outcome` and its `reason`, the `guardrail`
that held the action back or sent it for approval, the `approval` it waits for, the `job`
launched, and the `trace_id` of the event's [trace](#metrics-and-traces). `fired` marks the
decisions that count toward the circuit breaker. For a rule that [checks its fixes](#checking-fixes),
`check` names the check of the action and `check_outcome` gives its outcome. For a rule with a [pattern](#patterns),
`details.pattern` holds the key's window when the rule decided: its `kind`, the `events` it
holds, `seen` of `needed`, and `until` when it ends; a `cleared` decision names the event that
cleared it in `details.cleared_by`.

| Outcome | Meaning |
|---|---|
| `not_matched` | The filter didn't hold for the event, or failed on it, or the event matches none of the pattern's conditions. |
| `launched`, `notified`, `posted` | The rule acted. |
| `throttled` | `once_within` held the event back. |
| `waiting`, `deduplicated` | `once_after` or a pattern keeps the event for its window, or already has one with its key (for a pattern, 1,000 events). |
| `expired` | The event left its pattern's window before the pattern was complete, or was received after the window moved past it. |
| `cleared` | An event of an absence's second condition came within the window: the rule doesn't fire. |
| `ignored` | The event matches a sequence's step whose step before it hasn't come, or an absence's second condition with nothing waiting. |
| `refused` | The owner may no longer run the rule, which stopped. |
| `failed` | The action failed, such as a launch the template refused. |
| `error` | An expression failed on the event, such as a key that is not a string. |
| `dropped` | The rule was disabled, or changed mode, pattern or key, before its window ended. |
| `held` | A [guardrail](#guardrails) held the action back: `guardrail` names it. |
| `shadow` | In `shadow` mode, what the rule would have done. |
| `awaiting_approval` | The action waits for the workflow approval in `approval`. |
| `denied`, `timed_out`, `canceled` | The approval was denied, timed out, or canceled. |

A `not_matched` decision names the part of the filter that failed. With the filter
`event.type == "alert.firing" && event.data.labels.alertname == "DiskFull"` and a `HighCPU`
alert, the reason is `The filter's condition event.data.labels.alertname == "DiskFull" is
false.`, and `details.filter` holds:

```json
{
  "expression": "event.data.labels.alertname == \"DiskFull\"",
  "start": 32,
  "end": 73,
  "values": [{"expression": "event.data.labels.alertname", "value": "HighCPU"}]
}
```

`start` and `end` are the part's offsets in the filter, and `values` what its operands were,
at most five. A long value is summarized: a string by its length, an object by its keys, a list
by its size. When the filter failed on the event, such as on a key the event doesn't have,
`error` says why. The decision holds no copy of the event: the event is in the stream's log.

To keep the log small, a `not_matched` decision is kept as long as its event, for its stream's
`retention_days`. The other decisions are kept for **Days event rule decisions are kept**
(`EVENT_RULE_DECISION_RETENTION_DAYS`, 90 by default), or longer when their stream keeps its
events longer; `0` keeps them as long as their events. The management job
**Cleanup Event Streams** removes them, the throttle keys that expired more than a day ago, and
the pattern windows a day past their deadline, and the checks of fixes settled before the oldest
decisions it keeps.
The decision log is partitioned by day, like the event log.

## Backtests

A backtest runs a rule over a period of the event log, as `shadow` mode would have, and says
how many times the rule would have fired, on which keys and hosts, and what its guardrails would
have held back. It records no decision and takes no throttle key, so you can run it on a rule in
any mode.

To backtest a saved rule, post to `/api/v2/event_rules/N/backtest/`. To try a change first, add
the rule's fields that you'd change: the backtest runs that draft and leaves the rule as it is.
To backtest a rule you haven't saved, post all its fields to `/api/v2/event_rules/backtest/`:

```sh
curl -u admin -H 'Content-Type: application/json' https://shevek.example.com/api/v2/event_rules/7/backtest/ -d '{
  "since": "2026-11-14T00:00:00Z",
  "until": "2026-11-15T00:00:00Z",
  "host_lock": true
}'
```

| Field | What it sets |
|---|---|
| `since`, `until` | The period, in RFC 3339. By default, the last 24 hours. |
| `max_events` | The most events to read, at most 10,000 (the default). |

The answer has the counts (`events`, `matched`, `fired`, and `firings`, the actions, which a
pattern's window counts once for all its events), the `outcomes` and the `held` actions
by guardrail, the `keys` and `hosts` that fired most, at most 100 of each, the circuit
`breakers` that tripped, the filter's `misses` grouped by the part that failed, and the first
200 `decisions` that matched. `truncated` is `true` when the period held more events than
`max_events`, or the backtest stopped at its 30-second limit: `until` is then the last event read.

For a rule with an event [check](#checking-fixes), `checks` counts the firings whose key a
resolving event of the log resolved in time (`resolved`), those it didn't (`unresolved`), the
`action_failed`, and the `pending` ones whose window was still open at `until`; `resolved_rate`
is `resolved` out of the three. Those events resolved the keys without the rule's actions, or
by the actions taken then: in `shadow` mode, the rate is how many fixes would have looked good
anyway. Each decision that fired has its `check_outcome`, and the event that resolved it in
`resolved_by`. Check templates don't run in a backtest.

A backtest approximates what happened. Its `approximations` list says how:

- Throttles, `once_after` windows, patterns' windows and circuit breakers start empty at
  `since`. A pattern's window still open at `until` stays `waiting`, and an absence fires at
  its deadline only if that is before `until`.
- Maintenance windows, change freezes, inventories and templates are today's.
- The blast radius counts the jobs that the job history shows running at each event's time,
  but the rule's own, and the launches that the backtest simulates. A simulated launch runs as
  long as the template's last finished jobs took on average, or five minutes.
- An action that would ask for approval counts as `awaiting_approval`, and as a firing.
- An action's check starts when the action fires, and lasts the template's average run time
  and `check_window`. A key not fixed counts toward the circuit breaker, and doesn't ask for
  approval.

To run a backtest, you need to see the rule, its streams, and the template, notification
template or stream it acts on. Otherwise Shevek refuses with `403`.

## Testing rules offline

`shevek rules test DIR` runs sample events through the event rules of a
[GitOps](gitops.md) directory, without a server, and compares the decisions with the ones you
expect. Run it in the CI of the repository that declares your rules. Tests are YAML documents
of kind `EventRuleTest`, in any file of the directory; a sync skips them. This test checks the
rule in [Alertmanager remediation](#alertmanager-remediation):

```yaml
kind: EventRuleTest
name: Restart once per instance an hour
spec:
  rule: Restart on ServiceDown        # the EventRule, by name
  start: "2026-11-02T08:00:00Z"       # when the first event is received
  events:
    - type: alert.firing
      data: {labels: {alertname: ServiceDown, instance: web1, job: nginx}}
      expect:
        outcome: fired
        key: web1
        extra_vars: {service: nginx}
    - at: 10m                         # received 10 minutes after start
      type: alert.firing
      data: {labels: {alertname: ServiceDown, instance: web1, job: nginx}}
      expect: throttled
    - at: 75m
      type: alert.firing
      data: {labels: {alertname: DiskFull, instance: web1}}
      expect:
        outcome: not_matched
        reason: event.data.labels.alertname == "ServiceDown"
```

An event is a CloudEvent's `type`, `data`, and optionally `id`, `source`, `subject`, `time` and
`extensions`. An event without `expect` is only read, such as an alert resolved that settles a
check. Or it is a `payload` as a stream of `format` receives it, such as `alertmanager`,
with optional `headers`: a payload can make several events, and `expect` then takes one
expectation, or a list of one for each event. `at` is a duration after `start`, or a date and
time; without `at`, an event is received a second after the one before. `rule` can be left out
when the directory has one rule. `until`, a duration after `start` or a date and time, ends the
test: a window still open then keeps its events `waiting`. Without `until`, the test ends once
every window has ended, so an absence fires and an incomplete count, `all` or sequence expires.

`expect` is the outcome alone, or an object with the `outcome` and any of these:

| Field | What it checks |
|---|---|
| `key` | The event's key. |
| `guardrail` | The guardrail that held the action back or sent it for approval. |
| `reason` | Text that the reason holds; for `not_matched`, the part of the filter that failed and its values. |
| `extra_vars`, `limit` | For a launch: the variables listed, and the limit. |
| `message` | For a notification: the message. |
| `event_type`, `event_data` | For a posted event: its type and data. |
| `check` | For a rule with an event [check](#checking-fixes): the check's outcome, `fixed`, `not_fixed`, `action_failed` or `pending`, or in `shadow` mode `resolved` or `unresolved`. The test's later events resolve the key. Without `until`, a check that no event resolved is `not_fixed`; with `until`, one whose window is still open then is `pending`. |

The outcomes are `fired` (the rule acted, or would have in `shadow` mode), `awaiting_approval`,
`held`, `throttled`, `deduplicated`, `waiting`, `expired`, `cleared`, `ignored`, `not_matched`
and `error`. The test checks the filter, the key, both throttles, the pattern and its conditions,
the circuit breaker, the rule's mode and `window_action`, the
maintenance windows and change freezes the directory declares for the rule or for every rule,
and the action's expressions, which it type-checks against the test's events. The blast radius
(`max_concurrent_runs`, `host_lock`, `max_group_share`) needs the jobs running on a server, and
windows that list only inventory groups need the inventory: the test doesn't check them, and an
expectation of a hold by one of them fails. A check template runs on the server too: an
expectation of its `check` fails. A check that finds a key not fixed counts toward the circuit
breaker, as on the server. A `once_after` window still open at the end of a test
fires. This test checks the absence rule in [Patterns](#patterns), declared in git:

```yaml
kind: EventRuleTest
name: Escalate when ServiceDown is not resolved within 15 minutes
spec:
  rule: Escalate a ServiceDown that stays down
  events:
    - type: alert.firing
      data: {labels: {alertname: ServiceDown, instance: web1}}
      expect: {outcome: fired, key: web1}  # at the end of the window
    - at: 6m
      type: alert.firing
      data: {labels: {alertname: ServiceDown, instance: web2}}
      expect: cleared
    - at: 10m
      type: alert.resolved
      data: {labels: {alertname: ServiceDown, instance: web2}}
      expect: cleared
```

```console
$ shevek rules test -v rules/
ok    rules_test.yml#1  Restart once per instance an hour (3 events)
1 test, 1 passed, 0 failed
```

`shevek rules test` exits with `0` when every test passes, `1` when a test fails, and `2` when
a document doesn't load or a rule's expression doesn't compile. `-v` lists the tests that pass
too. The repository's [`docs/examples/rules`](examples/rules) directory holds a rule, a change
freeze and their tests.

## Metrics and traces

`/metrics`, which needs [a token](observe.md), publishes these metrics for each node. Streams and rules are labelled by their ID,
never by key or event value:

| Metric | What it counts |
|---|---|
| `shevek_event_stream_received_total{stream}` | Events a stream stored. |
| `shevek_event_stream_duplicates_total{stream}` | Events a stream dropped as already received. |
| `shevek_event_stream_refused_total{stream, reason}` | Requests a stream refused: `invalid`, `unauthorized`, `forbidden`, `not_found`, `too_large`, `rate_limited`, `unavailable` or `error`. `stream` is empty when the URL names no stream. |
| `shevek_event_stream_lag_seconds{stream}` | A histogram of the seconds from an event's receipt to the rules' decisions on it. |
| `shevek_event_stream_backlog_events{stream}` | The events the rules still have to decide, as of the node's last batch. |
| `shevek_event_rule_matched_total{rule}` | Events the rule's filter held for. |
| `shevek_event_rule_decisions_total{rule, outcome}` | Decisions by outcome. A decision that waits for a window or an approval counts again when it gets its final outcome, such as `launched` or `failed`. |
| `shevek_event_rule_held_total{rule, guardrail}` | Actions a guardrail held back. |
| `shevek_event_rule_checks_total{rule, outcome}` | [Checks of fixes](#checking-fixes) settled, by outcome. |

With tracing on (`OTEL_EXPORTER_OTLP_ENDPOINT`), each event the rules decide has a trace: a span
`event_stream event`, with a span `event_rule decide` for each rule that matched it, and the
spans of the job it launched under that. The trace continues the event's own: the CloudEvents
`traceparent` extension, or the `traceparent` header of the request that carried the event.
An event without one starts a new trace. A decision's `trace_id` names its trace, and an event
the rule posts carries the trace on.

## Exactly once

Each stream's events are decided in order, by one node at a time: a node holds a stream while it
holds the stream's lock in PostgreSQL. A node decides a batch of events in one transaction:
the decisions, the actions (the job, the notification, the posted event) and the stream's new
position commit together, or not at all. If a node stops during a batch, the node that takes the
stream over starts where the last commit stopped, so no event is lost or decided twice. A
decision is unique for each rule and event, so an event read again, or sent again with the same
ID, never acts twice.

A rule acts on the events it reads while it is enabled: one created or enabled now starts with
the next event.

## Alertmanager remediation

This rule restarts the service that an Alertmanager alert names, at most once an hour for each
instance. The stream is the one in [Alertmanager](event-streams.md#alertmanager); the job template
`Restart service` prompts for variables and the limit:

```sh
curl -u admin -H 'Content-Type: application/json' https://shevek.example.com/api/v2/event_rules/ -d '{
  "name": "Restart on ServiceDown",
  "organization": 1,
  "streams": [3],
  "filter": "event.type == \"alert.firing\" && event.data.labels.alertname == \"ServiceDown\"",
  "key": "event.data.labels.instance",
  "throttle": "once_within",
  "throttle_window": 3600,
  "unified_job_template": 12,
  "extra_vars": {"service": "event.data.labels.job", "summary": "event.data.annotations.summary"},
  "limit": "event.data.labels.instance.split(\":\")[0]"
}'
```

Each alert launches `Restart service` on its instance's host, with the variables `service` and
`summary`. The same alert sent again at Alertmanager's `repeat_interval` is a duplicate, and a new
one for the same instance within the hour is `throttled`. To declare the rule in git instead, see
[GitOps](gitops.md).
