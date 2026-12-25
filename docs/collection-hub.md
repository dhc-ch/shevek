# Collection hub

Shevek serves Ansible collections on Galaxy's v3 API, in the URLs of galaxy_ng (Automation
Hub), so `ansible-galaxy` and `ansible-builder` install from it unchanged. It keeps collections
only: build execution environments with `ansible-builder` and push them to your own registry.

Collections belong to namespaces (`/api/v2/collection_namespaces/`), each owned by an
organization. A namespace's name is unique in Shevek and is the first part of its collections'
names (`acme` in `acme.tools`): lowercase letters, digits and single underscores, starting with
a letter, up to 64 characters. A namespace that has collections can't be renamed or deleted.
An organization's administrators create its namespaces; their collections are
[published](#publishing-a-collection) with `ansible-galaxy collection publish`, and wait in
`staging` until an approver of the namespace publishes them.

## Who sees a collection

You see and install a namespace's collections when you can see the namespace: as a member,
admin or auditor of its organization, a system administrator or auditor, or with the
`CollectionNamespace Read` or `CollectionNamespace Admin` role on it. Anyone else gets `404`, on
the collection, its versions and its download alike, and lists leave it out: a client then goes
on to its next server, and the namespaces of other organizations stay unknown. Every call but
the API's root needs a user: a personal token (`/api/v2/tokens/`, `read` scope is enough), sent
as `Authorization: Token <token>`, which is what `ansible-galaxy` sends, or `Bearer <token>`;
basic authentication while `AUTH_BASIC_ENABLED` is on; or a session.

That is the `published` repository. The `staging` repository (uploads waiting for approval) and
the `rejected` one are read only by the namespace's curators: whoever may upload, approve or
change there (the `CollectionNamespace Upload`, `Approve` and `Admin` roles, the organization's
administrators), the organization's auditors, and system administrators and auditors. A
namespace's readers and its organization's members get `404` there, and jobs' read tokens read
neither. The curators install from `/api/galaxy/content/staging/` to try a version before
approving it.

A [remote](#remotes)'s repository is read by the members and auditors of the remote's
organization, its jobs, and system administrators and auditors, whatever namespaces its
collections are in.

## URLs

| What | Path |
|---|---|
| Server for `ansible-galaxy` (the published repository) | `/api/galaxy/content/published/`, or `/api/galaxy/` |
| Server for a remote's repository | `/api/galaxy/content/<repository>/` |
| Collections | `/api/galaxy/v3/plugin/ansible/content/published/collections/index/` |
| A collection, its versions | `.../index/<namespace>/<name>/`, `.../index/<namespace>/<name>/versions/` |
| A version | `.../index/<namespace>/<name>/versions/<version>/` |
| Its artifact | `/api/galaxy/v3/plugin/ansible/content/published/collections/artifacts/<namespace>-<name>-<version>.tar.gz` |
| Upload (`POST`) | `/api/galaxy/v3/artifacts/collections/`, `/api/galaxy/content/<repository>/v3/artifacts/collections/` or `/api/galaxy/v3/plugin/ansible/content/<repository>/collections/artifacts/` |
| An upload's import | `/api/galaxy/v3/imports/collections/<id>/` |
| Approve or reject (`POST`) | `/api/galaxy/v3/collections/<namespace>/<name>/versions/<version>/move/<from>/<to>/` |
| Deprecate (`PATCH`), delete (`DELETE`) | a collection's or a version's path above |

Older clients' paths, `/api/galaxy/content/published/v3/collections/...` and
`/api/galaxy/v3/collections/...`, answer the same. Lists are paginated as Pulp's: `limit` (10 by
default, at most 100) and `offset`, with `meta.count`, `links` and `data`; versions come highest
first. A version's `download_url` starts with the address the client reached Shevek at, which
`ansible-galaxy` also sends its token to.

## ansible-galaxy

To install from Shevek before Galaxy, list it in `ansible.cfg`:

```ini
[galaxy]
server_list = shevek, galaxy

[galaxy_server.shevek]
url = https://shevek.example.com/api/galaxy/content/published/
token = <a personal token>

[galaxy_server.galaxy]
url = https://galaxy.ansible.com/
```

Or set the same in the environment: `ANSIBLE_GALAXY_SERVER_LIST=shevek,galaxy`,
`ANSIBLE_GALAXY_SERVER_SHEVEK_URL` and `ANSIBLE_GALAXY_SERVER_SHEVEK_TOKEN`. `ansible-galaxy`
asks every server for a collection's versions and takes the highest that matches, whichever
server has it: to make sure a private collection comes from Shevek, give its server in
`requirements.yml`:

```yaml
collections:
  - name: acme.tools
    version: ">=1.0.0,<2.0.0"
    source: https://shevek.example.com/api/galaxy/content/published/
```

## Publishing a collection

To publish, you need the `CollectionNamespace Upload` or `Admin` role on the namespace, or to
administer its organization, and a personal token with the `write` scope. Build the collection
and publish it to Shevek's server:

```sh
ansible-galaxy collection build acme/tools/
ansible-galaxy collection publish acme-tools-1.0.0.tar.gz --server shevek
```

`ansible-galaxy` waits for the import and prints its warnings and errors; `--no-wait` returns at
once. Whatever the upload's path names, the version lands in `staging`, or in `published` when
its namespace's `auto_approve` is on, and then [signed](#signing-collections). The namespace
must exist: an upload doesn't create it.

The import runs while the upload is answered, so the first poll finds it finished. Its log
(`messages`, each with its `level` and `time`) gives each check's result, and `error` why it
failed, with a code:

| Check | On failure |
|---|---|
| The artifact's SHA-256 is the one `ansible-galaxy` sent (a warning when none came) | `checksum_mismatch` |
| A gzip'd tarball, at most `HUB_MAX_UPLOAD_SIZE` (100 MiB; `413` above it), 1 GiB once decompressed, 50,000 members | `invalid_artifact` |
| No member outside the collection: no absolute path, no `..`, no link pointing out, no device or FIFO, no member twice | `invalid_artifact` |
| `MANIFEST.json` and `FILES.json` at the root; `MANIFEST.json`'s SHA-256 of `FILES.json`, and `FILES.json`'s of each file, match; every file is listed | `checksum_mismatch`, `invalid_artifact` |
| The metadata: namespace, name, a semantic version, authors, the readme in the artifact, tags, licenses, dependencies as `namespace.name: <range>` (warnings when `requires_ansible` or a license is missing) | `invalid_metadata` |
| The namespace exists and you can see it | `namespace_not_found` |
| You may upload to it | `permission_denied` |
| The version isn't there yet, in any repository: a version is uploaded once | `duplicate_version` |

The tarball is read in memory; nothing of it is written to disk. Imports are also on
`/api/v2/collection_imports/`, for the uploader and the namespace's curators. Failed imports,
and those whose version was deleted, are deleted after 30 days.

## Approving a collection

A namespace's approvers (the `CollectionNamespace Approve` or `Admin` role, the organization's
administrators and its Approval role) approve what waits in `staging`, or reject it, on
`/api/v2/`:

```sh
curl -X POST -H "Authorization: Bearer $TOKEN" https://shevek.example.com/api/v2/collection_versions/42/approve/
curl -X POST -H "Authorization: Bearer $TOKEN" https://shevek.example.com/api/v2/collection_versions/42/reject/
```

Or with galaxy_ng's move, `POST .../move/staging/published/` (or `.../staging/rejected/`): it
answers `202` with galaxy_ng's task ids, `null`, as the move is done. A version moves between
`staging`, `published` and `rejected`, in any direction: rejecting a published version
withdraws it. Approval [signs](#signing-collections) the version.
`/api/v2/collection_versions/?repository=staging&namespace=<id>` is the queue; each version's
`summary_fields` give its repositories, its import and its signatures, and `reviewed_by` who
last moved it. The next requirements install of a job sees the change: the cache is keyed by the
published versions of its organization's namespaces.

The roles on a namespace, assignable to users and teams:

| Role | Gives |
|---|---|
| `CollectionNamespace Admin` | The owner: change the namespace (`auto_approve` too), upload, approve, deprecate, delete |
| `CollectionNamespace Upload` | Upload, and read `staging` and `rejected` |
| `CollectionNamespace Approve` | Approve and reject, and read `staging` and `rejected` |
| `CollectionNamespace Read` | Read and install what is published |

Upload and Approve are apart so that whoever publishes a collection needn't be who approves it.
An organization's administrators hold all of them on its namespaces, its members only Read.

## Deprecating and deleting

A namespace's owners deprecate a collection, as galaxy_ng does: `PATCH` its path with
`{"deprecated": true}` (`false` to undo), or `/api/v2/collections/<id>/`. A deprecated
collection still installs, without a warning from `ansible-galaxy`: the flag is in its entry for
whoever lists the hub's collections. Shevek answers with the collection, at once, where
galaxy_ng answers with a task.

They also delete a version (`DELETE` its path, or `/api/v2/collection_versions/<id>/`) or a
whole collection, answered `204`. A published version can't be deleted while it is the only one
that meets what needs it: a requirement of a project of the namespace's organization, read from
its requirement files at each sync, or a dependency of another published collection version.
`used_by` (`/api/v2/collection_versions/<id>/used_by/`, `/api/v2/collections/<id>/used_by/`)
lists them, each with the range it asks for, and `effect`: `blocks` when the deletion would
leave it unmet, `none` when another version meets it. Versions in `staging` and `rejected` are
deleted freely.

A collection's `used_by` also lists the execution environments whose image holds it, as their
last contents read reports, with the version they hold and `effect` `none`: deleting the
collection doesn't change an image.

## Module and plugin docs

After each upload's import, and after a sync mirrors a version, Shevek reads the version's
README (the file `galaxy.yml` names, up to 512 KiB) and the docs of its modules, plugins and
roles with `ansible-doc --metadata-dump`, as galaxy-importer does. A background worker on each
node reads one version at a time, the newest first, in a private temporary directory removed
afterwards, and gives up after 10 minutes. Versions uploaded before Shevek read docs are read too.

`ansible-doc` imports some of the collection's Python code, so it runs where jobs run. The
`HUB_COLLECTION_DOCS` setting (Settings, System) chooses where:

| Value | Where `ansible-doc` runs |
|---|---|
| `isolated` (default) | In the organization's default execution environment (`SHEVEK_DEFAULT_EE_IMAGE` without one), with podman or docker and no network; or, with runtime `none`, as a job user of its own. A node with neither that runs in a Kubernetes cluster with a service account that may create pods, such as the Helm chart's replicas with `containerGroups.rbac`, reads them in a pod of that image. Any other node reads no docs. |
| `server_user` | Also as the server's own user, on a node with none of these. Set it only when you trust uploaders as you trust the server. |
| `off` | Nowhere: no docs are read. |

A docs pod runs as a container group's job pod does: in the node's namespace, created with
the node's service account (the chart's Role allows it), with the shim streaming the artifact in
and the docs out. It's named `collection-docs-<version id>-…`, labelled
`shevek-collection-docs: "<version id>"`, and deleted once the docs are read or the 10 minutes
are up, `SHEVEK_KEEP_JOB_PODS` aside. The registry credential of the organization's execution
environment becomes the pod's image pull secret.

The chart's NetworkPolicy `<release>-collection-docs` selects these pods by that label. It lets
nothing connect to them, and lets them connect only to the release's control pods on port 8052,
which their shim streams to, and to the cluster's DNS (`collectionDocs.networkPolicy.dns`,
CoreDNS's `k8s-app: kube-dns` by default). It holds only where the cluster's network plugin
enforces NetworkPolicy, as Calico and Cilium do; on a cluster whose plugin doesn't, the pods
have the network of any pod. NetworkPolicies add up: a policy of your own that selects every pod
of the namespace, as a default-deny policy with egress rules often does, gives the docs pods its
egress too. Leave them out of it with a `matchExpressions` entry
`{key: shevek-collection-docs, operator: DoesNotExist}` in its `podSelector`. To ship your own
policy for them instead, set `collectionDocs.networkPolicy.enabled: false`.

A version whose docs can't be read still installs; its docs say why. They are on
`/api/v2/collection_versions/<id>/docs/`: `state` (`pending`, `reading`, `read`, `none` when
they weren't read, `failed`), the last read's `message`, the README, and `contents`, the type,
name and short description of each module and plugin. `?type=module&name=greet` gives one's
full docs, as `ansible-doc --metadata-dump` reports them. Approvers read a version's docs again
with `POST /api/v2/collection_versions/<id>/read_docs/`. galaxy_ng's `docs-blob/`
(`.../index/<namespace>/<name>/versions/<version>/docs-blob/`) answers with the same docs, and
the README as escaped text in a `<pre>` rather than rendered HTML.

## The hub in the UI

**Collection hub** in the navigation has these pages:

- **Collections**: the collections you can see, each with its latest version, where it is, and
  its tags. Search by words, or with `namespace:`, `tag:`, `repository:`, `signed:` and
  `deprecated:`; the chips under the search filter by repository and signature, and a tag
  filters by it. A collection's page has these tabs:
  - **Overview**: the README; the `ansible-galaxy` command and the `requirements.yml` entry that
    install the chosen version, by default the newest published one; its details and
    dependencies; and what uses it: the projects whose requirements name it, the collection
    versions that depend on it, and the execution environments whose image holds it.
  - **Docs**: its modules, plugins and roles, and each one's parameters, notes, examples and
    return values.
  - **Versions**: every version you can see; approvers review, sign or publish them from here, and
    owners delete them.
- **Namespaces**: each namespace's collections, its owners, uploaders, approvers and readers,
  its uploads with their import logs, and its roles.
- **Collection approvals**: what waits in `staging`, and what was rejected. A version's review
  page shows its import log and its files compared with the previous version's, or another
  version's, and publishes or rejects it.
- **Remotes**: the remotes and their last sync. A remote's page shows its requirements, the URL
  to install from its repository, and its syncs. System administrators create, change, delete
  and sync remotes.
- **Signing keys**: the keys, the active one first, and the keyring's URLs. System
  administrators rotate the key here.

The comparison is `/api/v2/collection_versions/<id>/diff/`, against the highest version below it
that you can see, or `?against=<id>`: each file `added`, `removed` or `changed`, with a unified
diff of text files. A binary file, a file over 256 KiB, and what comes after 2 MiB of diffs in
all are listed without their diff (`omitted`).

## Signing collections

Approval signs the version's `MANIFEST.json` with Shevek's active signing key: a detached,
armored GPG signature, as galaxy_ng's signing service makes. `ansible-galaxy` checks that
signature, then `MANIFEST.json`'s checksum of `FILES.json`, then `FILES.json`'s checksum of each
file, so one signature covers the whole collection. A version published by an upload to a
namespace with `auto_approve` is signed the same way.

Shevek makes its first key (RSA 3072, user ID `shevek collection hub`) when it first signs.
The private key is wrapped by the [master key](secrets.md#master-key), as credentials' secrets are, and
never leaves Shevek: `/api/v2/collection_signing_keys/` shows each key's fingerprint, public key
and state, not its private key.

A version's signatures are in its v3 detail, in galaxy_ng's shape: `signatures`, each with
`signature`, `pubkey_fingerprint`, `signing_service` (`ansible-default` for Shevek's own,
`null` for an uploaded one) and `pulp_created`. They are also on
`/api/v2/collection_versions/<id>/signatures/`, with who signed (`signer`, the key's user ID),
with which key (`pubkey_fingerprint`, and `signing_key` for Shevek's), and who had it signed
(`created_by`: the approver, or the uploader).

### The public key

Anyone can download the public keys of Shevek's keys, the active one first:

| File | Format | For |
|---|---|---|
| `/api/galaxy/keyring.asc` | Armored | `gpg --import`, a GPG Public Key credential |
| `/api/galaxy/keyring.gpg` | gpg's keyring | `ansible-galaxy --keyring` |

To install and verify with the signature checked:

```sh
curl -fsSO https://shevek.example.com/api/galaxy/keyring.gpg
ansible-galaxy collection install acme.tools --keyring keyring.gpg --required-valid-signature-count +1
ansible-galaxy collection verify acme.tools --keyring keyring.gpg
```

Or set `gpg_keyring` and `required_valid_signature_count` in the `[galaxy]` section of
`ansible.cfg`. Keep the `+`: without it, a collection that has no signature at all passes.
`install` refuses an artifact whose `MANIFEST.json` the signatures don't match ("Not installing
acme.tools because GnuPG signature verification failed."); `verify` reports a changed
`MANIFEST.json` as a failed signature and a changed file as modified content. `ansible-galaxy`
runs `gpg`, which must be installed; give it a `GNUPGHOME` of its own if `~/.gnupg` isn't
writable. `ansible-galaxy` keeps a version's details, signatures included, a day in its response
cache: after a signature is added or deleted, pass `--clear-response-cache` once.

### Signing a version by hand

`POST /api/v2/collection_versions/<id>/sign/` signs a published version with the active key, if
that key hasn't: for versions published before Shevek signed, or after a rotation that didn't
sign them. It takes the Approve role, as approval does.

### Uploading signatures

A namespace's approvers add signatures made elsewhere, by a release team's key for example. Sign
the `MANIFEST.json` of the artifact, as published, and post the signature with the signer's
public key:

```sh
tar -xzf acme-tools-1.0.0.tar.gz MANIFEST.json
gpg --armor --detach-sign --local-user releases@example.com MANIFEST.json
gpg --armor --export releases@example.com > releases.asc
jq -n --rawfile signature MANIFEST.json.asc --rawfile public_key releases.asc '{$signature, $public_key}' |
  curl -X POST -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" --data @-     https://shevek.example.com/api/v2/collection_versions/42/signatures/
```

Shevek checks the signature against the version's `MANIFEST.json` with that public key, and
records the key's fingerprint and user ID, and who uploaded it. A version takes one signature
per key. A signature with a binary notation is refused: OpenPGP.js and go-crypto add one by
default (a salt), and `ansible-galaxy` can't read gpg's report of it; sign with `gpg`. Approvers
also delete signatures (`DELETE /api/v2/collection_version_signatures/<id>/`), uploaded or not.

The hub's keyrings hold Shevek's keys only: a client counts an uploaded signature when its own
keyring has the signer's key, which you hand out as you choose (each signature's `public_key`
holds it). galaxy_ng's own signature upload, through Pulp, isn't served.

### Rotating the key

A system administrator makes a new key:

```sh
curl -X POST -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json"   -d '{"name": "shevek collection hub 2027", "email": "hub@example.com"}'   https://shevek.example.com/api/v2/collection_signing_keys/
```

The new key becomes the active one and signs approvals from then on. With `sign_published`
(`true` by default) it also signs every published version at once, beside their older
signatures. The old key is retired (`retired` gives when): its signatures are still served, and
its public key stays in the keyrings, so clients that know only the old key go on installing.
Once they have the new one, delete the old key (`DELETE /api/v2/collection_signing_keys/<id>/`):
its signatures go with it. The active key can't be deleted. A key's name and email are set when
it is made; its description can change.

### Requiring signatures in projects

A project installs its collections only with valid signatures when it has a
`collection_signature_validation_credential`: a GPG Public Key credential, which you need the
Use role on. Paste `keyring.asc` in it, with other signers' keys if you want them to count.
`collection_signature_count` (1 to 10, 1 by default) is how many valid signatures each
collection needs. AWX has no such setting: the two fields are Shevek's, beside AWX's
`signature_validation_credential`, which checks the project's own files (ansible-sign).

Each job's requirements install then runs `ansible-galaxy collection install` with the
credential's keys as its keyring, `--required-valid-signature-count +<count>` and `--no-cache`,
whatever `GALAXY_TASK_ENV` or the project's `ansible.cfg` say, and with a `GNUPGHOME` in the
install's private directory. A collection with fewer valid signatures fails the install, and the
job with it (`Project requirements: installing requirements failed`); the output says which
collection and why. The requirement covers every collection the project installs, from any
Galaxy server: a collection its server serves no signature for fails it. Roles aren't checked. The requirements cache is keyed by the requirement and by the hub's signatures, so an
install cached without the requirement, or before a signature was deleted, doesn't count.

`gpg` must be in the job's execution environment. The all-in-one image and `awx-ee` have it;
add the `gpg` (Debian, Ubuntu) or `gnupg2` (Fedora, RHEL) package to others. An execution node's jobs run its own `gpg` unless they run in a
container.

## ansible-builder

`ansible-builder` installs an execution environment's collections with `ansible-galaxy`, so it
takes the same configuration. To keep the token out of the image, pass it as a build argument of
the stage that installs collections:

```yaml
# execution-environment.yml
version: 3
dependencies:
  galaxy: requirements.yml
additional_build_files:
  - src: ansible.cfg   # server_list and url as above, without the token
    dest: configs
additional_build_steps:
  prepend_galaxy:
    - COPY _build/configs/ansible.cfg /etc/ansible/ansible.cfg
    - ARG ANSIBLE_GALAXY_SERVER_SHEVEK_TOKEN
```

```sh
ansible-builder build --tag registry.example.com/acme-ee:1.0 \
  --build-arg ANSIBLE_GALAXY_SERVER_SHEVEK_TOKEN="$TOKEN"
```

To build only with signed collections, give `ansible-builder` the hub's keyring and the count, as
for `ansible-galaxy`; the base image needs `gpg`:

```sh
curl -fsSO https://shevek.example.com/api/galaxy/keyring.gpg
ansible-builder build --tag registry.example.com/acme-ee:1.0 \
  --galaxy-keyring keyring.gpg --galaxy-required-valid-signature-count +1 \
  --build-arg ANSIBLE_GALAXY_SERVER_SHEVEK_TOKEN="$TOKEN"
```

Shevek builds no images: run `ansible-builder` where you build the others.

## Jobs

A job installs its project's `collections/requirements.yml` from its organization's Galaxy
credentials, in order. To install from the hub, add the managed **Collection Hub** credential to
the organization's Galaxy credentials (`POST /api/v2/organizations/<id>/galaxy_credentials/`).
It holds no token: each install gets a read token of its own, for the namespaces of the
project's organization, deleted when the install ends. Should that fail, it expires 5 minutes
after the install's timeout (`DEFAULT_PROJECT_UPDATE_TIMEOUT`, an hour without one). An install
the requirements cache answers gets no token. With the Collection Hub credential, the cache's
key includes the published versions of the organization's namespaces, the repositories of its
[remotes](#remotes), and their signatures: an approval, a rejection, a deletion, a sync or a
signature makes the next job install again. A project can
[require signatures](#requiring-signatures-in-projects).

The install reaches Shevek where it runs:

| Where the job runs | The hub's address |
|---|---|
| A process on Shevek's node | `SHEVEK_INTERNAL_URL`, else the listen address on loopback |
| A container on Shevek's node, or a container group's pod | `SHEVEK_SERVICE_URL`, else `SHEVEK_BASE_URL` |
| An execution node | `SHEVEK_BASE_URL`, which its agent connects to |

## Remotes

A remote mirrors collections of another Galaxy server into a repository of its own, so that
jobs and `ansible-builder` install them from Shevek, without reaching the internet, and the
same versions each time, as Private Automation Hub's remotes do. The server is
galaxy.ansible.com, Red Hat's Automation Hub, or another galaxy_ng. Each sync is a job, with
its output and its status, that you start, schedule and notify on as a project update.

System administrators create remotes, at `/api/v2/collection_remotes/`:

| Field | What it holds |
|---|---|
| `organization` | The organization whose members and jobs read the remote's repository, and that owns the namespaces its syncs create. |
| `credential` | An **Ansible Galaxy/Automation Hub API Token** credential of the server: see below. |
| `requirements_file` | The collections to mirror, as a `requirements.yml` lists them. |
| `sync_dependencies` | Mirror their dependencies too: `true` by default. |
| `signature_validation_credential` | A **GPG Public Key** credential: then syncs keep only the signatures its keys verify, and only the versions that have one. See [Signatures](#signatures). |
| `proxy_url` | The proxy syncs go through. Empty: the server's `HTTPS_PROXY`, if any. |
| `tls_validation` | Check the server's TLS certificate: `true` by default. |
| `repository` | The repository the remote syncs into, set when you create it: lowercase letters, digits, `-` and `_`. Empty: one from the remote's name. |

`galaxy_credential` is the remote's managed credential, `Collection Hub: <repository>`, which
Shevek creates with the remote, in its organization, and deletes with it.

### The server

The remote's credential gives the server's URL, and its token when the server needs one:

| Server | Galaxy Server URL | Auth Server URL | API Token |
|---|---|---|---|
| galaxy.ansible.com | `https://galaxy.ansible.com/` | | |
| Red Hat's Automation Hub, certified content | `https://console.redhat.com/api/automation-hub/content/published/` | `https://sso.redhat.com/auth/realms/redhat-external/protocol/openid-connect/token` | Your offline token |
| Red Hat's Automation Hub, validated content | `https://console.redhat.com/api/automation-hub/content/validated/` | as above | as above |
| Another galaxy_ng, or Private Automation Hub | Its repository's URL, such as `https://hub.example.com/api/galaxy/content/published/` | | Its API token |

To get Red Hat's offline token, sign in to console.redhat.com and load the token on the
Automation Hub's **Connect to Hub** page (`https://console.redhat.com/ansible/automation-hub/token`).
Each sync exchanges it at the SSO server for access tokens, as `ansible-galaxy` does, and gets
another when one expires. An offline token that isn't used for 30 days expires: a scheduled
sync keeps it in use.

Shevek finds the server's API as `ansible-galaxy` does: the URL, else the URL with `api/`
appended. The token goes to the server's own host only: a download that redirects elsewhere,
to object storage for example, goes there without it.

### The requirements file

The remote's `requirements_file` lists collections as a `requirements.yml` does, each a name, or
a name and a version range:

```yaml
collections:
  - name: community.docker
    version: ">=4.8.0,<5.0.0"
  - name: ansible.posix
    version: "==2.1.0"
  - kubernetes.core
```

A sync mirrors every version in each collection's range: a name alone mirrors all of them.
Pre-releases come only when the range names them (`==2.1.0-beta.1`). With `sync_dependencies`,
each mirrored version's dependencies come too, at the highest version in the range it asks for
that passes the [signature check](#signatures), and theirs. Collections only: the file refuses
`roles:`, a `source:` (make a remote for that server), and a `type:` other than `galaxy`. Quote
a version (`"1.0"`): YAML reads `1.0` as a number.

### Syncing

To sync, `POST /api/v2/collection_remotes/<id>/sync/`: Shevek answers `202` with the new
`collection_sync` job, at `/api/v2/collection_syncs/<id>/`, with its output at `stdout/` and its
events at `events/`. Creating a remote doesn't sync it. Schedules (`schedules/`) and
notification templates (`notification_templates_started/`, `_success/`, `_error/`) attach to
the remote as to a project.

A sync adds what is new, and a version the server no longer has stays: only the
[signature check](#signatures) takes a version out of the repository. A version is mirrored once: when the hub has it already, in any repository, with the
same SHA-256, the sync adds it to the repository; with another SHA-256, the hub keeps its own,
and the sync fails and says so. A version waiting in `staging`, or rejected, makes the sync fail
until an approver decides. A collection the server doesn't have, or no version of it in the
range, fails the sync too, after the rest is mirrored, and so does a range in which the
[signature check](#signatures) skips every version.

Each artifact is checked as an upload is (its checksums, its size up to `HUB_MAX_UPLOAD_SIZE`,
its members). Namespaces the hub doesn't have are created in the remote's organization; versions
of a namespace the hub has go into that one.

### Signatures

A sync mirrors each version's signatures, as the server gives them in its v3 detail, with the
origin `remote`. Red Hat signs its certified content. Without `signature_validation_credential`
they are kept unchecked, each with the fingerprint of the key it names, for clients to check
with their own keyring. With it, only the signatures its keys verify are kept, and a version
with none is skipped: the sync's output says so on the version's line, and lists every skipped
version at the end. A skipped version doesn't fail the sync while its range has another one:

- For a requirement, another version in its range that the sync mirrors, or that the
  repository already holds, meets it.
- For a dependency, the sync tries the next lower version in its range, down to the lowest.

A requirement or a dependency left with no version in its range that passed the check fails the
sync, after the rest is mirrored: the job explanation names it as unmet.

A sync with `signature_validation_credential` also checks the versions already in the
repository, as it checks new ones, before it judges any requirement. Setting the credential, or
changing its keys, is enough to hold what earlier syncs mirrored to them:

- A version loses the signatures the keys don't verify.
- A version left with none leaves the repository. The output's first lines say so, and it is
  listed with the skipped versions. When no other repository holds it, the hub deletes the
  version and its artifact.

A version that another repository holds too keeps all its signatures, even when it leaves the
remote's repository. Signatures belong to the version, so one these keys don't verify can be
the one that the other repository's clients check, such as Shevek's own in `published`.

Versions in a remote's repository aren't signed by Shevek's own key: to install them with
`--keyring`, give the keyring of their signers.

### Installing from a remote's repository

For an organization's jobs to install from the remote, add its managed credential, the
remote's `galaxy_credential`, to the organization's Galaxy credentials
(`POST /api/v2/organizations/<id>/galaxy_credentials/` with `{"id": <credential>}`), before
Galaxy's or in its place. As with the **Collection Hub** credential, each install gets a read token of its own. Members of
the organization install with `ansible-galaxy` from `/api/galaxy/content/<repository>/` with
their personal token, as from `published`.

### Proxies and local addresses

A sync reaches the server from Shevek's node, through the remote's `proxy_url`, else the
node's `HTTPS_PROXY`. It refuses loopback, link-local and unspecified addresses and cloud
metadata services, the server's and the proxy's: a server or a proxy on Shevek's own host
needs an entry in `HUB_REMOTE_ALLOWED_LOCAL_ADDRESSES` (Settings, System): an address
(`127.0.0.1`), a network (`127.0.0.0/8`) or an address and port (`127.0.0.1:8080`).

### Without internet access

To bring collections to a Shevek that can't reach the server, download them on a machine that
can, with their dependencies, and import the directory:

```sh
ansible-galaxy collection download -r requirements.yml -p collections/
# copy collections/ to the Shevek node, then:
shevek hub import --organization Default collections/
```

`shevek hub import` reads the server's configuration as `shevek serve` does
(`SHEVEK_DATABASE_URL`, `SHEVEK_SECRET_KEY`, the storage settings). It imports the artifacts
the directory's `requirements.yml` lists, as `ansible-galaxy collection download` writes it, or
each `*.tar.gz` without one, and prints a line for each:

| Option | What it does |
|---|---|
| `--repository` | The repository to import into: `published` (the default), `staging`, or a remote's. Into `published`, Shevek signs each version as an approval does. |
| `--organization` | The organization that owns the namespaces the import creates. Without it, an artifact of a namespace the hub doesn't have fails. |
| `--keyring` | A file of public keys, armored or binary: then only the signatures they verify are kept, and an artifact without one is skipped. |

`ansible-galaxy collection download` writes no signatures. To import some, put each artifact's
signatures, armored, in a file beside it named after it with `.asc`
(`community-docker-4.8.1.tar.gz.asc`), or list them in the artifact's `signatures:` in
`requirements.yml`, as files of the directory (`file://<name>`). A version the hub has already,
with the same SHA-256, gets the signatures it lacks; with another, it fails. The command exits
with `1` when an artifact fails, after importing the others.

## Storage

Collection artifacts are kept in the database by default. To keep them in object storage, set
the `HUB_STORAGE_*` settings (Settings, System, or `/api/v2/settings/system/`), as the
[job event archives'](backup.md#job-event-archives): `HUB_STORAGE` (`database`, `s3`, `azure_blob`), the
bucket or container, the endpoint, the region and the credential. Objects are named
`<prefix><INSTALL_UUID>/<sha256>/<namespace>-<name>-<version>.tar.gz` (`HUB_STORAGE_PREFIX`,
`collections/` by default). Artifacts stored before a change stay where they are; a deleted
version's object is deleted at the next maintenance (every 10 minutes). A backup holds the
database only: keep the bucket's own backups or versioning.
