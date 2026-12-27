# Coming from AWX

Organizations, projects, inventories, credentials, templates, workflows, schedules and roles work as
in AWX. The API is AWX's `/api/v2`, so the `awx` command, the `awx.awx` collection and the Terraform
provider work with Shevek's address.

To copy an AWX's configuration, see [Migrate from AWX](../migrate-from-awx.md).

## Where things are

| In AWX | In Shevek |
|---|---|
| Dashboard | **Now** |
| Workflow visualizer | The **Visualizer** tab of a workflow |
| Workflow approvals | **Approvals** |
| Activity stream | **Activity** |
| Topology view, instances, instance groups | **Instances** |
| Applications and tokens | **Tokens**, in **Profile and tokens** |
| Ad hoc command | **Run command…**, on an inventory's hosts |
| Management jobs, settings | The same names, for superusers |

## What is new

- [Follow a job](follow-a-job.md): a grid of hosts and tasks, and what changed since the last success
- [Run it again](follow-a-job.md#run-it-again): a workflow from the step that failed, or a job with
  some values changed
- **Folders,** which group objects and carry roles
- **History,** with a comparison and a way back, on templates
- [Surveys](job-templates.md#ask-questions-with-a-survey) whose choices come from inventories, git or
  an API, and questions that depend on others
- Conditions, loops and typed outputs in [workflows](workflows.md)
- The [self-service portal](portal-request.md)
- [Event streams and rules](events.md), in place of Event-Driven Ansible
- The [collection hub](collections.md), in place of Galaxy NG
- [Launch policies](administer.md#restrict-launches-with-policies), maintenance windows and change
  freezes
- [Reports and drift](reports.md)
- [Assistants](administer.md#let-an-assistant-use-shevek)

## What is missing

[Parity](../parity.md) compares both, feature by feature. Subversion projects, and RADIUS and TACACS+
sign-in, aren't supported.
