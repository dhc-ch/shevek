# API and commands

The API follows AWX `/api/v2` so the `awx` CLI, the `awx.awx` collection and the Terraform
provider work against it. Additions: `/api/v2/folders/`, `/<resource>/<id>/history/`
(diff and revert), `/api/v2/openapi.json`, `/api/v2/settings/oidc/test/` (mapping dry-run),
`/api/v2/settings/maps/test/` (organization and team maps dry-run),
`/api/v2/settings/connections/test/` (LDAP, OIDC and SAML connection tests).

The API describes itself at `/api/docs/`, in the browser.

## Relaunch with changes

`POST jobs/N/relaunch/` and `workflow_jobs/N/relaunch/` take the fields of a launch, to change what the
job ran with. An empty body runs it again as it was, as in AWX.

- **A field that isn't given stays the job's,** and so does one that repeats the job's value. `null`
  goes back to the template's value.
- **The template must ask for what changes.** Another field is refused with a 400, as at launch.
- **`extra_vars` replaces** all the variables and survey answers the job was launched with. Without it,
  they all stay. `$encrypted$` keeps the job's secret of that name. Variables that the template doesn't
  ask for stay too, and computed answers are computed again.
- **Secrets** that the job was given in its variables or survey answers can be used again with other
  values only by the user who typed them, or a superuser: another value, such as a URL, could send them
  elsewhere. Anyone else types new ones, or relaunches without changes.
- **Rights and [launch policies](launch-policies.md)** apply as at launch: a new inventory or credential
  needs its Use role, and a policy can refuse the relaunch.
- **A workflow** with changes runs its template as it is now. Without changes, it runs the steps it had.
  `{"nodes": "failed"}` can't be combined with changes, nor `{"hosts": "failed"}` with a `limit`.

`GET` on the same address returns `defaults`, the job's values in the shape of a template's launch
defaults, with its secrets as `$encrypted$`, or left out when you can't use them again.

```sh
curl -u admin -H 'Content-Type: application/json' https://shevek.example.com/api/v2/jobs/42/relaunch/ \
  -d '{"limit": "web02", "extra_vars": {"version": "1.4.1"}}'
```

## Import an inventory file

`shevek inventory-import` is `awx-manage inventory_import`, with the same options. It runs
`ansible-inventory` on the machine running the command and records the import as an update
of a `file` source of the inventory:

```bash
shevek inventory-import --inventory-name Production --source /etc/ansible/hosts --overwrite
```

The other commands: [backup and restore](backup.md), [encryption keys](secrets.md#master-key),
[instances](instances.md#commands), [importing from AWX](migrate-from-awx.md) and
[testing event rules](event-rules.md#testing-rules-offline).
