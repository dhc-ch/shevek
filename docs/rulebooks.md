# Rulebooks and EDA's API

Moving from Event-Driven Ansible: importing its rulebooks as [event rules](event-rules.md), and the API its collection uses.

## Importing rulebooks

Shevek imports the rulebooks of [ansible-rulebook](https://ansible.readthedocs.io/projects/rulebook/)
1.3: it translates each ruleset into event streams, event connectors and event rules, and
reports, for each source, rule and action, whether it translated it, and why not. Every rulebook
belongs to a project:

- **A project's files.** Each sync of a git project imports the `.yml` and `.yaml` files at the
  top of `extensions/eda/rulebooks/` and `rulebooks/` that hold a list of rulesets, at most 200
  files of 1 MiB each. Files in subdirectories, and other YAML files, are left out. To import
  the project's last checkout again without a sync, post to
  `/api/v2/projects/N/import_rulebooks/`; a manual project, which has no sync, imports its
  directory's rulebooks that way. A rulebook that can't be imported doesn't fail the sync: its
  log says why.
- **An uploaded file.** To upload one, post to `/api/v2/rulebooks/` with `name`, `project` and
  `rulesets`, the rulebook's YAML. Each change to `rulesets` or `variables` imports it again.

`GET /api/v2/projects/N/rulebooks/` lists a project's rulebooks. A rulebook has these fields:

| Field | What it holds |
|---|---|
| `name`, `project` | The file's name, or its path when two files have the same name; the project. |
| `path` | The file in the project. Empty: an uploaded rulebook. |
| `rulesets` | The rulebook's YAML. |
| `variables` | The rulebook's variables, as ansible-rulebook's `--vars`: `vars.name` in conditions, `{{ name }}` in the arguments of sources and actions. You can set them on a file's rulebook too. |
| `source_streams` | The sources that an existing event stream feeds instead of their own, as EDA's source mappings: `{"<source name>": <stream ID>}`. A source without a name is `__SOURCE_n`, the rulebook's nth source. A mapped source gets no stream or connector of its own: its ruleset's rules read the stream. You can set them on a file's rulebook too, with a stream you can see. |
| `revision`, `imported` | The project's revision the file came from; when the rulebook was last imported. |
| `import_error` | Why the last import couldn't read the rulebook. The objects of the import before stay as they were. |
| `report` | What became of each ruleset, source, rule and action: `translated`, `partial` or `not_translated`, the `reasons` for what isn't, the `notes` where Shevek behaves otherwise than ansible-rulebook, and the `object` each piece became. `summary` counts the rules by status. |

`/api/v2/rulebooks/N/event_streams/`, `event_connectors/` and `event_rules/` list the objects a
rulebook's imports made, and `POST /api/v2/rulebooks/N/import/` imports it again. Whoever can
view the project can view its rulebooks and their reports; adding, changing, deleting and
importing a rulebook takes the right to change the project. Rulebooks aren't a GitOps kind:
their project's git repository already holds them.

In the UI, a project's **Rulebooks** tab lists them, imports them again and uploads one; a
rulebook's page shows its report and source mappings, with a link to each object. Its **Edit**
page sets the variables and maps each source to an event stream. The editor of an imported rule
leaves its streams, conditions and action alone, and changes its description, mode, fix check
and guardrails.

### What an import makes

The objects are named after the project, the rulebook, the ruleset and the source or rule, such
as `ops/rulebooks/web.yml: Web / Deploy`. They belong to the project's organization.

- **Sources.** `ansible.eda.webhook` becomes a `generic` event stream, and
  `ansible.eda.alertmanager` an `alertmanager` stream: senders post to the stream's receiver URL
  rather than to the plugin's host and port, and authenticate with the stream's credential.
  Any other source becomes an event connector that runs the plugin, and posts to a
  CloudEvents stream of the ruleset. The `eda.builtin` sources of ansible-rulebook run as their
  twins in `ansible.eda`. A source from a directory (`ansible-rulebook -S`) isn't translated.
- **Rules.** Each action of a rule becomes an event rule; `debug` and `print_event` alongside
  another action are recorded by that action's decisions.
- **Templates.** `run_job_template` and `run_workflow_template` name a template by `name` and
  `organization`. The import looks it up among the templates the importing user can view: the
  person who uploaded or imported the rulebook, or else the user who last changed the project.
  A template that doesn't exist is reported; create it, and import the rulebook again. The
  names may come from the rulebook's variables, not from the event.

An import makes nothing that acts. Its rules start disabled, in `shadow` mode, with no owner;
its streams start without a credential, so they refuse events; its connectors start disabled.
To turn a ruleset on:

1. Give each stream a credential, and each connector its execution environment and
   credentials, then enable the connectors.
2. Enable each rule in `shadow` mode, and read its decisions against real events.
3. Move the rules to `auto` or `approval` (see
   [Moving a rule from shadow to auto](event-rules.md#moving-a-rule-from-shadow-to-auto)).

### Importing again

Each import updates the objects of the import before: a rule, a source or an action that
stays in the rulebook keeps its object, with its ID, its history and its decisions. The
translated fields follow the rulebook: the filter, the key, the pattern, the throttle, the
action and its template, variables and limit. What an operator decides stays: `enabled`,
`mode`, the description, the guardrails, the checks, the stream's credential, retention and
test mode, and the connector's execution environment and credentials. A rule that is new in
the rulebook starts disabled; an object whose piece left the rulebook is deleted; a file that
left the project takes its rulebook and objects with it.

An enabled rule whose translation changed is checked again, as its owner. When the owner can't
use the new template or stream, the import disables the rule, and its `stopped_reason` says
why.

Changing a translated field of an imported object by hand answers `409` and names the fields
to change in the rulebook; deleting an imported object answers `409` too. Deleting an uploaded
rulebook deletes its objects. To delete a file's rulebook, remove the file and sync the
project.

### How rulebooks translate

**Conditions** become CEL filters. Shevek translates `==`, `!=`, `<`, `<=`, `>`, `>=`, `+`
and `-` on numbers, `and`, `or`, `not`, `is defined`, `is not defined`, `in`, `not in`,
`contains`, `not contains`, `is search`, `is match` and `is regex` with `ignorecase` and
`multiline`, `is select` and `is selectattr` with their operators, `vars.` from the
rulebook's variables, and `{{ }}` with `default(value)` in the arguments of sources and actions.
As in ansible-rulebook, a condition on an attribute the event lacks doesn't hold, and a bare
attribute holds only when it is `true`.

**Patterns.** `all` becomes an `all` pattern, with its `timeout`, or else the ruleset's
`default_events_ttl`, as the window. `any` becomes one filter that holds for any of the
conditions. `not_all` with 2 conditions and a `timeout` becomes an `absence` pattern. The
actions of a rule with several conditions read its events as `events.m_0`, `events.m_1` and so
on. A throttle's `once_within` and `once_after` become the rule's throttle, keyed by its
`group_by_attributes`, and `accumulate_within` a `count` pattern of `threshold` events.

**Ruleset options.**

- `match_multiple_rules` false (the default): an event goes to the first rule it matches, so
  each rule's filter leaves out the events of the rules before it. True: each rule acts on
  every event it matches.
- `default_events_ttl` is the window of the ruleset's patterns, 2 hours by default.
- `execution_strategy`: see the differences below.
- `gather_facts` isn't translated: Shevek's rules don't see the hosts' facts.
- `hosts` is the limit of a launch that sets none, when its event names no hosts in
  `event.meta.hosts`, and of every such launch of a rule with several conditions.

**Actions.**

| ansible-rulebook | Shevek |
|---|---|
| `run_job_template`, `run_workflow_template` | `launch`, with `job_args.extra_vars` and `job_args.limit`, the variable `ansible_eda` (the ruleset, the rule and the event or events, as ansible-rulebook sets it), `retries` and `delay` as `retries` and `retry_delay`, and `post_events` and `set_facts` as `post_artifacts`. The template must prompt for variables and the limit: otherwise AWX leaves them out, and so does the rule, with a note. |
| `post_event`, `set_fact` | `post_event` to the ruleset's stream, or the stream of the ruleset it names. |
| `debug`, `print_event` | `log`: the message, or the event, in the decision log. |
| `run_playbook`, `run_module`, `shutdown`, `retract_fact` and the others | Not translated: the report says why. |

### Differences from ansible-rulebook

Where Shevek can't do what ansible-rulebook does, the import reports the piece as not
translated rather than approximating it. Where it does it otherwise, the report notes it:

- **Facts.** Shevek keeps no facts. `set_fact` and `set_facts` post an event that the rules
  match once, as it comes, and conditions on `fact.` read that event. `retract_fact` isn't
  translated.
- **Joins.** A condition reads the event it tests: a condition on `events.` or `facts.`, such
  as `events.m_0.host == events.m_1.host`, isn't translated.
- **Sequential execution.** ansible-rulebook runs a ruleset's actions one at a time and waits
  for each job. Shevek's rules act as their events come; to keep jobs from overlapping, set
  `max_concurrent_runs` or `host_lock`.
- **Actions of a rule.** Each action is a rule of its own: they act on the same events without
  waiting for each other.
- **Alertmanager.** The stream gives the rules each alert, as ansible-rulebook with
  `skip_original_data: true`, and takes an alert again only when its status or start changes.
  ansible-rulebook acts again on each notification that repeats an alert; Shevek acts once,
  unless the throttle would let it act again. `event.payload`, `event.meta.endpoint` and
  `event.meta.headers` aren't translated.
- **Webhooks.** `event.meta.endpoint` and `event.meta.headers` aren't translated, and the
  plugin's `token` and `hmac_secret` are the stream credential's.
- **Expressions.** `*` and `/`, which ansible-rulebook 1.3 parses but doesn't evaluate, and
  regular expressions that Go's RE2 doesn't take, such as lookaheads, aren't translated.
- **Patterns.** An `absence` window opens on an event of the first condition only, where
  ansible-rulebook's `not_all` opens it on either; an event can count for several conditions of
  an `all` pattern, where ansible-rulebook matches it with one. A throttle on a rule with
  several conditions isn't translated: such a rule acts once per window.

Shevek's tests import every example rulebook of ansible-rulebook 1.3.2 and of the ansible.eda
2.13.0 collection. They also give the same Alertmanager notifications to an Alertmanager
rulebook run by ansible-rulebook itself and imported into Shevek, and check that each launches
the jobs and logs the messages that `test/testdata/rulebooks/alertmanager.expected.json` lists,
written from ansible-rulebook's semantics. Shevek launches one job fewer, for the alert that
Alertmanager sends again.

## EDA's API

Shevek answers the API of Event-Driven Ansible's controller, `/api/eda/v1/`, so the
`ansible.eda` collection's modules and the Terraform provider's EDA data source work against
it. `/api/` lists it as AAP does (`"apis": {"eda": "/api/eda/"}`). It is a view of Shevek's
own objects, with EDA's field names, filters, pagination (`page`, `page_size` up to 200,
`count`, `next`, `previous`), errors (`{"field": ["message"]}`, 404 for an unknown page) and
authentication (basic or a token, as `/api/v2/`). RBAC is Shevek's: a user sees and changes
what Shevek's roles let them, and an object they can't see answers 403.

| EDA | Shevek |
|---|---|
| `organizations/`, `teams/`, `users/`, `users/me/` | organizations, teams, users (EDA's user list shows fewer fields than a user's page, as EDA's does) |
| `role_definitions/`, `role_user_assignments/`, `role_team_assignments/` | Shevek's roles; EDA's `Organization Auditor` is `Organization Audit` |
| `credential-types/`, `eda-credentials/`, `credential-input-sources/` | credential types (a new one is `cloud` unless it says), credentials (one of a name per organization, as EDA has it), input sources; `test/` and `copy/` as Shevek's |
| `decision-environments/` | execution environments: `image_url` is the image, `pull_policy` the pull option |
| `projects/`, `projects/N/sync/` | git projects; `import_state` from the last sync, `import_error` its explanation, `proxy` and `verify_ssl` as below |
| `rulebooks/`, `rulebooks/N/sources/` | the rulebooks a project's syncs import ([Importing rulebooks](#importing-rulebooks)), and their sources with EDA's names (`__SOURCE_n` for one without a name) and the rulebook's hash |
| `event-streams/` | event streams, with EDA's `uuid`, `event_stream_type` (the credential's) and `additional_data_headers` |
| `activations/` | below |
| `users/me/awx-tokens/` | controller tokens, kept for each user, never shown |

A project's `proxy` (`scm_proxy` in `/api/v2/`, encrypted) is the HTTP proxy git syncs and
checks out through, its password shown as `$encrypted$`; `verify_ssl: false` turns off git's
certificate check. In the UI, a git project's form sets them as **Proxy** and **Check the TLS
certificate**. A stream's `additional_data_headers` names request headers its events
keep: each becomes an attribute of the event, named in lowercase letters and digits
(`X-Request-Id` is `event.xrequestid` in a rule). `Authorization`, `Proxy-Authorization` and
`Cookie` are never kept. EDA's senders post to `/api/eda/v1/external_event_stream/<uuid>/post/`,
which takes the same events as the stream's own URL.

### Activations

An activation runs a copy of one of a project's rulebooks: creating one uploads the rulebook to
the same project under the activation's name (the activation's ID is that rulebook's), with
`extra_var` as its variables, and imports it into connectors and rules of its own. The
project's rulebook, its objects disabled and in shadow mode, is left as its import made it, so
two activations of one rulebook are independent, and `rulebooks/` doesn't list activations'
copies. EDA-only settings (`restart_policy`, `log_level`, `restart_on_project_update`,
`enable_persistence`, the rule engine credential and the controller token) are kept in
`eda_activations`.

- **Enabled.** Enabling an activation, at its creation or later, enables its connectors with the
  activation's credentials, decision environment and restart policy, and its rules in `auto`
  mode, owned by the user who enabled it: the rules then act with that user's rights, as any
  rule ([Event rules](event-rules.md)). Disabling turns both off. Since creating or enabling an
  activation changes its connectors and rules as its user, it takes the `EventConnector Admin`
  role on each connector and `EventRule Automate` on each rule (`EventRule Admin` to disable),
  or `Organization Admin`. The right to change the project, which an `Organization Project
  Admin` has, isn't enough: the `403` names the connector or rule and the role.
- **Status.** From its connectors: `running` when they run, `starting` while one starts or
  restarts, `failed` when one failed, `stopped` when disabled. An activation whose sources are
  all streams has no connector and is `running` while enabled.
- **Restart.** `restart/` restarts the connectors and counts in `restart_count`, as does a
  project sync that changes the rulebook of an activation with `restart_on_project_update`:
  the activation takes the new rulebook, the others keep theirs.
- **Copy.** `copy/` makes a disabled activation with the same settings and rulebook.
- **Source mappings.** `source_mappings` (YAML, kept as given) maps a source of the rulebook, by
  name and with the hash `rulebooks/N/sources/` gave, to an existing event stream: the rules
  read that stream instead of the source. A hash that no longer matches is refused.
- **Delete.** Deleting an activation deletes its rulebook and the connectors, rules and streams
  made from it; deleting a project deletes its rulebooks and activations.

What EDA has that Shevek doesn't: activations run no `ansible-rulebook`, so there is no
activation instance, log or `current_job_id` (each connector has its own runs and log), and
the rule engine credential, `enable_persistence` and `log_level` are kept but change nothing,
as Shevek keeps rules' state in PostgreSQL. `rules_fired_count` isn't given: a rule's
decision log has what it did. Rules that don't translate ([Differences from
ansible-rulebook](#differences-from-ansible-rulebook)) don't run in an activation either:
`status_message` counts them, and the activation's rulebook shows its report. The controller
token isn't used: rules launch jobs as their owner.

The `ansible.eda` 2.13.0 collection's integration targets run against Shevek nightly
(`compat/`, suite `eda`).
