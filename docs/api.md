# API and commands

The API follows AWX `/api/v2` so the `awx` CLI, the `awx.awx` collection and the Terraform
provider work against it. Additions: `/api/v2/folders/`, `/<resource>/<id>/history/`
(diff and revert), `/api/v2/openapi.json`, `/api/v2/settings/oidc/test/` (mapping dry-run),
`/api/v2/settings/maps/test/` (organization and team maps dry-run),
`/api/v2/settings/connections/test/` (LDAP, OIDC and SAML connection tests).

The API describes itself at `/api/docs/`, in the browser.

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
