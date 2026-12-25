# Migrate from AWX

`shevek import-awx` reads an AWX 24 database and copies its configuration:

- users (with their password hashes), organizations and teams;
- credential types and credentials, decrypted with AWX's `SECRET_KEY` and encrypted again
  with Shevek's keys;
- execution environments and instance groups;
- inventories and their sources;
- projects, job templates and workflows;
- system job templates and their schedules, and other schedules;
- notification templates (email, Slack and webhook);
- role grants;
- the login settings: LDAP, SAML, OIDC, GitHub, Google and Azure AD.

Job history and instances (nodes) are not imported. Import into a new Shevek: users and execution
environments that exist already there are kept, with a warning, and organizations of the same
name merged. AWX's managed credentials and execution environment map onto Shevek's own.

1. **Find AWX's database URL and `SECRET_KEY`.** With awx-operator, they are in the secrets
   `<awx>-postgres-configuration` and `<awx>-secret-key` (key `secret_key`); the bundled database
   is reachable with `kubectl port-forward svc/<awx>-postgres-15 5432`. In AWX's containers, the
   key is `/etc/tower/SECRET_KEY`.
2. **Dry run.** Everything is imported in a transaction that is then rolled back, and a report
   is printed: counts and warnings, for what is skipped (Subversion projects, inventory sources
   and notification types Shevek does not have, RADIUS and TACACS+ settings).

   ```sh
   shevek import-awx --source 'postgres://awx:...@awx-db:5432/awx' --secret-key "$AWX_SECRET_KEY" --dry-run
   ```

3. **Import.** Run it again without `--dry-run`, on a Shevek connected to its own database.
   AWX keeps running: the import only reads. A running Shevek sees the imported settings within
   5 seconds.
4. **After the import:**
   - sync the projects (Projects, **Sync**);
   - register execution nodes again (Instances, **Add node**, then the agent);
   - for container groups, check their credential or the service account;
   - for secret lookups that log in as the server itself (Vault's `kubernetes_role`, Azure Key
     Vault without a client secret), list their hosts in
     `CREDENTIAL_LOOKUP_SERVER_IDENTITY_HOSTS` ([Secret lookups](secrets.md#secret-lookups));
   - point users, webhooks and callbacks at Shevek's URL.

The `awx` CLI, the `awx.awx` collection and the Terraform provider work against Shevek
unchanged ([parity](parity.md)).

## What differs after an import

Through `/api/v2`, the imported objects match AWX's, with these exceptions:

- **What Shevek's install created stays.** `admin` keeps its account. `AWX EE (latest)` keeps
  the image of `SHEVEK_DEFAULT_EE_IMAGE`, and `default` stays Shevek's instance group, however
  it was set up in AWX.
- **Notification types.** Only email, Slack and webhook templates come along; the report lists
  the others, and their links are lost.
- **Computed values.** The callback and metadata URLs of the login settings come from Shevek's
  URL, and a project's `local_path` from its id, which changes when Shevek already uses it.
  Shevek counts the hosts and sources of an inventory, where AWX shows a counter it hasn't
  refreshed.
- **Empty values.** A workflow's unset `job_tags`, `skip_tags` and `scm_branch`, and an
  inventory's unset `host_filter`, read `""` where AWX has null.
- **Managed credential types.** AWS, Azure Resource Manager, Google Compute Engine, OpenStack,
  Satellite, Terraform and vCenter show their injectors, which AWX builds in code and shows as
  `{}`. An Azure Key Vault lookup needs no client, secret or tenant: without them, it uses
  Shevek's own Azure identity.

## How the importer is tested

`.github/workflows/import-awx.yml` runs by hand and every night from `full.yml`. It installs
AWX 24.6.1 and Shevek in kind, and `test/awximport/awximport.py` fills AWX through its API:
users, teams and role grants; credentials of several types, one a secret lookup; login settings;
regular, smart and constructed inventories; a project; job templates with a survey; a workflow
with an approval node; schedules and notification templates. It then checks that the dry run
changes nothing, imports, and compares the two servers through `/api/v2`: names, fields,
memberships, roles, surveys, workflow graphs, settings, and logins with the imported passwords.
Finally, an imported job template must succeed, with a playbook that checks the secrets it gets
from its imported credentials.

A difference or a warning fails the run unless `test/awximport/known-differences.yml` lists it
with its reason, and so does an entry that no longer matches anything. `test/importer_test.go`
is the fast test: the same importer on a copy of the AWX tables it reads.
