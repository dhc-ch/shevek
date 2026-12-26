# Secrets

The master key that protects the stored credentials, credentials read from a secret store at launch, and keeping secrets out of job output.

## Master key

Secrets (credential inputs, secret settings) are encrypted with data keys, which are wrapped by
the master key. The master key provider is `SHEVEK_KMS`:

- `local` (default): derived from `SHEVEK_SECRET_KEY`. Generate it with
  `openssl rand -hex 32` and store it like a password. Shevek warns at startup about a key of less
  than 32 characters: someone with a copy of the database could guess it.
- `vault-transit`: a Vault Transit key (`SHEVEK_KMS_VAULT_ADDR`, `_KEY`, and a token, AppRole or
  Kubernetes authentication). The key never leaves Vault.
- `azure-keyvault`: an Azure Key Vault key (`SHEVEK_KMS_AZURE_VAULT_URL`, `_KEY`, and a service
  principal, workload identity or managed identity).

Keep an escrow of the data keys offline: it recovers the secrets if the master key is lost.

```sh
shevek keys export > keys.json        # the data keys, in clear: store it offline
shevek keys import keys.json          # wrap them with the master key configured now
```

Each secret opens only in the table, column and row it was stored in: someone who can write to
the database can't have a secret decrypted by copying it to an object of theirs. Don't move
secrets between rows with SQL, or change the id of a row that holds some: what uses them then
fails with "it was encrypted for another field or object, or was changed since", until they are
entered again. Secrets stored by a build from before this check fail the same way. Backups keep
ids, so they restore as before.

**Rotation:**

- `shevek keys rotate` makes a new data key for new secrets; existing secrets keep theirs.
- To move to a **new master key** (a new secret, another KMS), set the new one in the usual
  variables and the old one with the `SHEVEK_OLD_` prefix (`SHEVEK_OLD_SECRET_KEY`,
  `SHEVEK_OLD_KMS`...), then run `shevek keys rewrap`, then start the nodes with the new key
  only.

## Secret lookups

Credentials of an external type (HashiCorp Vault, Azure Key Vault, CyberArk, Conjur, Centrify,
Thycotic, AWS Secrets Manager, GitHub App) fetch secrets from the address the credential gives, when
a job starts and when someone tests them. Anyone who may create a credential chooses that address, so
two things are refused unless a superuser allows them, on the Jobs settings page under "Secret
lookups" (roadmap M9-06):

- **Shevek's own identity.** Vault's Kubernetes login sends the pod's service account token,
  and Azure Key Vault without a client secret uses the server's workload identity
  (`AZURE_FEDERATED_TOKEN_FILE`) or managed identity. AWX sends them to any URL; Shevek only to
  the hosts in `CREDENTIAL_LOOKUP_SERVER_IDENTITY_HOSTS`, one per entry: `vault.example.com`,
  `vault.example.com:8200`, `*.vault.azure.net`, or `http://vault.vault.svc:8200` for plain
  HTTP (an entry without a scheme matches https only, one without a port any port). The workload
  identity's token goes to the cloud's own authority, or to an `authority_host` that is listed.
  Once a host is listed, anyone who may create a credential can read there whatever that
  identity can read: list only the vaults meant for it, and give the identity only what lookups
  need.
- **The server's own network.** Lookups refuse loopback, link-local and unspecified addresses
  and cloud metadata services, checked on the address they connect to.
  `CREDENTIAL_LOOKUP_ALLOWED_LOCAL_ADDRESSES` allows an address (`127.0.0.1`), a network
  (`127.0.0.0/8`) or an address and port (`127.0.0.1:8200`, for example a Vault agent beside
  Shevek, or a proxy on loopback). The metadata endpoint Azure's managed identity uses needs no
  entry. Through a proxy (`HTTPS_PROXY`), Shevek connects to the proxy, so only addresses
  written in a URL are checked: the proxy should refuse the same ones.

A refused lookup sends nothing, and says which setting would allow it. Lookups with a secret of
the credential's own (a Vault token, username and password, AppRole or certificate, an Azure
client secret) need no listing. The master key's Vault or Key Vault (`SHEVEK_KMS_*`), which the
operator configures, is not affected.

Testing a credential type with values not saved yet (`POST /api/v2/credential_types/N/test/`) is
for superusers, as in AWX; anyone who may use a credential tests it at `credentials/N/test/`.

### GitHub App tokens for private repositories

A project that clones from GitHub with a personal access token depends on one person's account,
and on a token that rarely expires. A GitHub App instead gets a token for each use, limited to
the repositories the app is installed on, that expires after an hour. The "GitHub App
Installation Access Token Lookup" type (`github_app_lookup`) is AAP's, with the same inputs;
AWX 24.6 doesn't have it.

1. In GitHub, create a GitHub App under the organization's **Settings > Developer settings >
   GitHub Apps**, with read-only access to **Contents** (and **Metadata**, which GitHub adds),
   and no webhook. Note its **App ID** or **Client ID**.
2. On the app's page, generate a private key. GitHub downloads it as a `.pem` file.
3. Install the app on the organization, for the repositories Shevek clones. The installation's
   URL ends with its ID: `https://github.com/organizations/<org>/settings/installations/59980338`.
4. In Shevek, create a credential of the type **GitHub App Installation Access Token Lookup**
   with the App ID or Client ID, the installation ID and the `.pem` file's contents. For GitHub
   Enterprise Server, set **GitHub API endpoint URL** to `https://<host>/api/v3`; for GitHub
   Enterprise Cloud with data residency, to `https://api.<subdomain>.ghe.com`. **Test** asks
   GitHub for a token.
5. Create a **Source Control** credential with the username `x-access-token`. Next to its
   password, select **lookup** and choose the lookup credential. Leave the lookup's description empty, or
   say what the token is for: the lookup doesn't use it.
6. Use the Source Control credential on the project, with the repository's HTTPS URL
   (`https://github.com/<org>/<repo>.git`).

Each project update gets a new token, which is hidden in its output like the credential's other
secrets. The same lookup can fill another credential's token field, for example a GitHub
Personal Access Token credential used by a webhook or a collection.

## Secrets in job output

A task that prints a secret, such as a `debug`, `-vvv`, or a failing `uri` or `command` that
echoes its arguments, would show it to anyone who may read the job. Shevek replaces each secret
it hands a run with `$encrypted$` before the output is stored, published on websockets, sent to
the log aggregator or archived (roadmap M12-02). AWX hides only the SCM password in project
updates.

What Shevek masks:

- **Values:** the fields a credential type marks secret, in every credential the run uses,
  including values a secret lookup fetched; survey password answers, generated ones included
  ([computed questions](surveys.md#computed-questions-value_from)); the passwords prompted at
  launch (SSH, privilege escalation, vault); and a template's secret outputs, from the
  `set_stats` task that publishes them on ([secret outputs](workflows.md#secret-outputs)). The credentials a run uses on its own are
  masked too: an inventory source's credential, a project's SCM credential, the execution
  environment's registry credential and the organization's Galaxy credentials.
- **Runs:** jobs, ad hoc commands, project updates and inventory updates.
- **The stored environment** (`job_env`): the values above, every variable whose name contains
  `PASS`, `SECRET`, `TOKEN` or `KEY` (except `*_KEY_FILE`), and passwords in URLs. The run itself
  gets the real values. As in AWX, lists can't be filtered on `job_env`; they can't be ordered
  by it either.
- **Fields:** each event's stdout, its task and play names, and its event data, keys and values.
- **Forms:** the value as given; JSON-escaped, as Go writes it and as Python's `json.dumps` does
  by default (`\u00fc` for `ü`); each of those escaped a second time, as a `to_json` inside a
  `debug` message is; and each line of a multi-line value, such as a private key.

An encrypted value (`$encrypted$v1$…`) is accepted only in the field that already holds it. Sent
to another credential, notification template, schedule, workflow node, survey or setting, it is
refused; in a launch's extra variables, it reaches the job as it is. Only password survey answers
and [secret outputs](workflows.md#secret-outputs) are decrypted for a job. Send `$encrypted$` to
keep a stored secret.

What it doesn't mask:

- **Values under 4 characters,** such as a PIN, which would hide ordinary text.
- **Transformed values:** base64, a hash, part of a value, or a value written with other
  escaping, such as a YAML string or a Python `repr`. Set `no_log: true` on tasks that print
  them.
- **What the run keeps rather than prints:** the job's artifacts (`set_stats`), which a workflow
  passes to its next nodes, and the facts it caches keep their values, except secret outputs,
  which are kept encrypted. Host names aren't masked.
- **Values Shevek didn't hand the run:** fields that aren't secret, such as a username, and
  secrets that the playbook reads itself, from a file or a lookup plugin.

Masking costs one pass over each event, whatever the number of secrets; see
[Benchmarks](benchmarks.md#secrets-in-job-output).
