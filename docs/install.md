# Install Shevek

Shevek is one binary (`shevek serve`) and a PostgreSQL database: 16 is the version CI tests, 13
or newer has what Shevek uses. The simplest installs are [Docker Compose](#docker-compose) and, without
Docker, [one executable](#one-executable-without-docker) with PostgreSQL inside. Two
images are built from the [Dockerfile](../Dockerfile):

- **default** (`ghcr.io/dhc-ch/shevek`): the server, git, ssh and PostgreSQL 16's client tools,
  without Python or Ansible. The Helm chart uses it: playbooks, inventory updates and the
  install of a project's roles and collections run in pods.
- **all-in-one** (`ghcr.io/dhc-ch/shevek-all-in-one`): the same, with ansible-core and
  ansible-runner, so that jobs can run inside the server's container
  (`SHEVEK_CONTAINER_RUNTIME=none`). Compose uses it, and so does the chart where Ansible runs
  outside job pods: its agent, and the replicas with `containerGroups.rbac=false`. The
  `shevek inventory-import` command needs it too.

An execution environment's image can't start with `-` or hold spaces or control characters:
podman and docker would read it as an option. One saved before this check, or
`SHEVEK_DEFAULT_EE_IMAGE`, fails its jobs with that message.

Whatever the install, choose the **master key** first (see [Master key](secrets.md#master-key)): with
the default local provider it is `SHEVEK_SECRET_KEY`, and losing it makes every stored
secret unreadable.

A new install starts with one organization, `Default`, whose Galaxy credential is the public
`Ansible Galaxy`, as in AWX. AWX's demo project, inventory, credential and job template aren't
created. Each start creates `Default` again when no organization is left. An
[import from AWX](migrate-from-awx.md) merges AWX's own `Default` into it.

## Docker Compose

For one machine: PostgreSQL and Shevek ([docker-compose.yml](../deploy/compose/docker-compose.yml)).
In an empty directory:

```sh
curl -fsSLO https://raw.githubusercontent.com/dhc-ch/shevek/main/deploy/compose/docker-compose.yml
[ -f .env ] || printf 'SHEVEK_SECRET_KEY=%s\nSHEVEK_DB_PASSWORD=%s\n' "$(openssl rand -hex 32)" "$(openssl rand -hex 16)" > .env
SHEVEK_ADMIN_PASSWORD='a strong password' docker compose up -d --wait
```

`SHEVEK_ADMIN_PASSWORD` creates the `admin` user, and resets its password at each start while it is
set. `SHEVEK_IMAGE_TAG` picks an [image](https://github.com/dhc-ch/shevek/pkgs/container/shevek-all-in-one)
other than the latest release: a version, such as `0.2.1`, or `main`, the newest build. The image has ansible-core only: a project's `requirements.yml`
installs the collections it needs. To build the image from a checkout instead, in `deploy/compose`:
`docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build`.

Then open `http://localhost:8052` and sign in as `admin`. Only this machine reaches it. To open it to
others, put a TLS proxy on the machine and set `SHEVEK_BASE_URL` to the proxy's URL
(`https://shevek.example.com`). For a proxy on another machine, also set `SHEVEK_PUBLISH_ADDRESS` to
the address that port 8052 listens on. Before that, read the
[hardening checklist](security.md#hardening-checklist). Keep `.env`, which
`docker compose` reads: its secret key decrypts the stored credentials, and its database password
applies only when the database volume is first created.

Without a secret key or a database password, Compose stops with "required variable ... is missing
a value", for every command: make `.env` with the command above.

If the log says "password authentication failed", the volume was created with another password, or a
variable exported in your shell replaces `.env`'s (`unset SHEVEK_SECRET_KEY SHEVEK_DB_PASSWORD`). To
start again without the data, `docker compose down --volumes` **deletes the database** and the
projects; then start as above.

Jobs run inside the Shevek container
(runtime `none`), each as a job user of its own; the log says "jobs run as job users" at
start. See [Job isolation](job-isolation.md).

## Kubernetes with Helm

The chart installs a complete setup: Shevek, a PostgreSQL 16 with a volume of its own, and the
passwords and keys they need. The cluster only needs a default storage class.

Each release (a `v*` tag) publishes the images and the chart, as `oci://ghcr.io/dhc-ch/charts/shevek`.
They are signed: see [Verify a release](verify.md).

```sh
helm install shevek oci://ghcr.io/dhc-ch/charts/shevek --namespace shevek --create-namespace \
  --set ingress.enabled=true --set ingress.host=shevek.example.com
kubectl -n shevek get secret shevek-secrets -o jsonpath='{.data.admin-password}' | base64 -d
```

Each push to `main` that passes CI also publishes the chart, as a pre-release of the next
release: version `<next release>-main.<commit time>` (UTC, `YYYYMMDDHHMMSS`), such as
`0.3.0-main.20270104110604`, whose default image is that commit's
`shevek:main-<commit time>-<commit>`. Helm skips pre-releases unless you pass
`--devel` (the newest) or `--version`.

From a checkout, the chart installs the images of `main`. To try a change, build the
image, push it where the cluster pulls from (or `kind load docker-image`), and install the chart
from `deploy/helm/shevek`:

```sh
docker build -t registry.example.com/shevek:dev .
docker push registry.example.com/shevek:dev
helm install shevek deploy/helm/shevek --namespace shevek --create-namespace \
  --set image.repository=registry.example.com/shevek --set image.tag=dev
```

The chart ([deploy/helm/shevek](../deploy/helm/shevek/values.yaml)) creates the master key,
the admin password and, with the bundled PostgreSQL, its password, in the secret
`shevek-secrets`, kept across upgrades and when the release is uninstalled. For production:

- a PostgreSQL of yours instead of the bundled one, which has a single replica:
  `--set postgresql.bundled=false --set postgresql.external.existingSecret=db`,
  the secret holding the URL under `url` (or `postgresql.external.key`: `uri` for the
  `<cluster>-app` secret of a CloudNativePG cluster);
- your own master key: `--set secretKey.existingSecret=shevek-master-key` (key `secret-key`), or
  a KMS (Vault Transit, Azure Key Vault) through `env`;
- `replicaCount: 2` or more (see [High availability](high-availability.md));
- jobs: nothing to set up. As in AWX, each playbook runs in a pod of its own, in the release's
  namespace, created with the chart's service account: the `default` instance group is a
  container group, and the replicas are control nodes, which run project updates and system
  jobs only. An instance group of yours that holds only replicas runs nothing: its jobs wait.
  Only superusers and an instance group's admins set its pod spec, which can mount any secret
  of the namespace. With `--set containerGroups.rbac=false` the replicas run the playbooks and
  have no Kubernetes token; container groups then need a Kubernetes credential, and the hub
  reads no collection docs in pods;
- a login to Vault with the pod's Kubernetes token: `--set serviceAccount.mountToken=true`,
  which playbooks can read too when they run on the replicas.
  Playbooks that run on the replicas (runtime `none`) run as the server's user there:
  the chart's `emptyDir` is writable by others, so job users are refused
  ([Job isolation](job-isolation.md)).

The pods run as their image's user, with no privileges, no capabilities, the `RuntimeDefault`
seccomp profile and a read-only root file system, with `emptyDir` volumes where they write
(`podSecurityContext` and `securityContext`, and the same under `postgresql` for the bundled
PostgreSQL, which runs as its image's `postgres` user, uid 999). With the `podman` or `docker`
runtime (`containerRuntime`, `agent.runtime`), give `securityContext` what the runtime needs.
The replicas' limits (`resources`: 2 CPUs and 2 GiB by default) set their capacity: the chart
passes them as `SYSTEM_TASK_ABS_CPU` and `SYSTEM_TASK_ABS_MEM`, so jobs that run on the
replicas don't take more forks than the limits hold. To run more jobs on each replica, raise
the limits.

### With Argo CD or Flux

They render the chart with `helm template`, where the lookup that keeps the generated secrets
finds nothing, so each sync would generate a new master key. Give the chart its secrets
instead (from External Secrets, Sealed Secrets...), with an external PostgreSQL, and turn off
the migration Job: Argo CD runs Helm's pre-upgrade hook before every sync, the first one
included, when the database does not exist yet. The replicas apply the migrations as they
start.

```yaml
admin:
  existingSecret: shevek-secrets     # key "password"
secretKey:
  existingSecret: shevek-secrets     # key "secret-key"
postgresql:
  bundled: false
  external:
    existingSecret: shevek-db-app    # a CloudNativePG cluster's secret
    key: uri
migrations:
  enabled: false
```

The images of `main` are published as `ghcr.io/dhc-ch/shevek:main-<commit time>-<commit>`, and
`shevek-all-in-one` with the same tag (UTC, `YYYYMMDDHHMMSS`), so they sort by date: Argo CD Image Updater can follow them with the
`alphabetical` strategy and `allowTags: regexp:^main-[0-9]{14}-[0-9a-f]{7}$`. When it, or
kustomize, changes the image, `SHEVEK_SHIM_IMAGE` keeps the chart's: copy the image into it
with a kustomize replacement, so container group job pods get the server's own version.
Pin the chart itself, as kustomize's `helmCharts` take it (`repo: oci://ghcr.io/dhc-ch/charts`), at a
release (`version: 0.2.1`) or, with the images of `main`, at one of its versions
(`version: 0.3.0-main.<commit time>`). Move it when the chart changes: the Image Updater moves only
the image.

## One executable, without Docker

From version 0.2.0, the binary of a [release](https://github.com/dhc-ch/shevek/releases) holds its own
PostgreSQL. On one Linux machine, download the archive for amd64 or arm64, then, as a normal user (not
root):

```sh
tar -xzf shevek_0.2.1_linux_amd64.tar.gz
./shevek_0.2.1_linux_amd64/shevek standalone
```

The first start takes a minute. It makes a data folder, `~/.local/share/shevek` (or `--data DIR`), with
the database, the secret key, the projects, and Ansible if `ansible-runner` and `ansible-playbook` aren't
on the PATH. Then it prints the address, <http://localhost:8052>, and the password of `admin`, which it
shows only once.

It needs:

- glibc 2.28 or newer: Debian 10, Ubuntu 20.04, RHEL 8 and later, on amd64 or arm64. Not Alpine;
- `git` for the projects, and `ssh` for the hosts;
- internet access at the first start, to install Ansible. Without it, install `ansible-core` and
  `ansible-runner` yourself first.

It is for one machine and one trusted team: playbooks run as the user that runs Shevek, so they can read
its files, the secret key included. For several nodes, or jobs kept apart from each other, use
[Kubernetes](#kubernetes-with-helm) or [Compose](#docker-compose).

**Keep a copy of `secret-key`**, which is in the data folder: without it, the stored credentials can't be
read.

The other commands work on it after `standalone`, with the same `--data`, while it runs or not:

```sh
shevek standalone createsuperuser --username admin --password '...'      # a forgotten password
shevek standalone backup -o shevek.tar.gz --passphrase-file pass.txt
```

### As a service

```sh
sudo install shevek_0.2.1_linux_amd64/shevek /usr/local/bin/shevek
sudo useradd --system --create-home --home-dir /var/lib/shevek --shell /usr/sbin/nologin shevek
sudo tee /etc/systemd/system/shevek.service >/dev/null <<'EOF'
[Unit]
Description=Shevek
Wants=network-online.target
After=network-online.target

[Service]
User=shevek
ExecStart=/usr/local/bin/shevek standalone --data /var/lib/shevek
KillMode=mixed
Restart=on-failure

[Install]
WantedBy=multi-user.target
EOF
sudo systemctl enable --now shevek
sudo journalctl -u shevek | grep 'Sign in'
```

`KillMode=mixed` lets Shevek stop its PostgreSQL last. To run another command on it:
`sudo -u shevek shevek standalone --data /var/lib/shevek list-instances`.

### Reach it from other machines

It listens on this machine only. Put a reverse proxy with HTTPS in front of it, and set
`SHEVEK_BASE_URL` to its address (`Environment=SHEVEK_BASE_URL=https://shevek.example.com` in the
service). Without a proxy, `--listen 0.0.0.0:8052` opens it to the network, where passwords then travel
unencrypted. The other [environment variables](configuration.md) work too, except
`SHEVEK_DATABASE_URL`.

To upgrade, see [Upgrade](upgrade.md). To move to a PostgreSQL of yours, or to Kubernetes,
[back it up and restore it there](backup.md#from-the-single-executable).

## From the binary, with your PostgreSQL

Each [release](https://github.com/dhc-ch/shevek/releases) has an archive for Linux on amd64 and one for
arm64, with the binary and its licenses. [Check its signature](verify.md#the-binaries), then:

```sh
tar -xzf shevek_0.2.1_linux_amd64.tar.gz
sudo install shevek_0.2.1_linux_amd64/shevek /usr/local/bin/shevek
```

A remote execution node runs the same binary, as `shevek agent`. To start a server:

```sh
export SHEVEK_DATABASE_URL=postgres://shevek:...@db:5432/shevek SHEVEK_SECRET_KEY=...
shevek createsuperuser --username admin --password '...'
shevek serve
```

`serve` applies the database migrations at start. It needs `git` for project syncs, and for
`SHEVEK_CONTAINER_RUNTIME` either `podman`, `docker`, or `none` with ansible-runner on the PATH.
