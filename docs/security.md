# Security

What Shevek protects, what it leaves to you, and what to set before others can reach it. To report a
vulnerability, see the [security policy](../SECURITY.md).

## Who is trusted with what

| Who | What they can do |
|---|---|
| A superuser | Everything: each secret is usable in a job, and a pod spec of theirs can mount any secret of the Kubernetes namespace. |
| An instance group's admin | Set the pod spec of its jobs, so the same access to the namespace's secrets. |
| Someone who may change a project's repository | Run code wherever its templates run, with their credentials. Protect the repository as you protect the credentials. |
| Someone who may run a template | Use its credentials through its playbook, without reading them. The playbook decides what that allows. Sharing the template takes the right to change it. |
| A remote execution node | Run the jobs it is given, with their credentials. |
| Someone with write access to the database | Change users and roles. The stored secrets stay encrypted: the master key isn't in the database. |

Someone who holds both the database, or a backup of it, and the master key can read every stored
secret. Keep them apart.

## What a job can reach

A playbook is code that you chose to run. Shevek limits what it can reach on Shevek's own side:

| Where the job runs | What separates it |
|---|---|
| A pod of its own (container group, the Helm chart's default) | Its own file system, and no Kubernetes token by default. The chart adds no NetworkPolicy for job pods, so a job reaches what the namespace's network allows, the database included. |
| `podman` or `docker` | A container for each job. |
| `none`, with job users (the all-in-one image) | A user for each job, which can't read the server's files or other jobs' files. It shares the container's network, so it reaches the database, whose password it doesn't have. |
| `none`, without job users | Nothing: use it for one trusted team only. |
| A remote execution node | What its own runtime gives, from the rows above. |

[Job isolation](job-isolation.md) has the details of the `none` runtime. In every case, a job reaches
the hosts of its inventory and the Internet as far as your network lets it.

As in AWX, SSH host keys aren't checked, neither for a job's hosts (`ANSIBLE_HOST_KEY_CHECKING` is
`False`) nor for git over SSH. On a network that you don't trust, use HTTPS for projects.

## What is readable without signing in

- `/api/v2/ping/`: the version, the install's UUID, and the names and capacity of the instances and
  instance groups, as in AWX.
- `/api/`, `/api/v2/` and `/api/v2/openapi.json`: the sign-in page's text and logo, and the API's
  description, without data.
- `/api/v2/auth/` and `/sso/metadata/saml/`: the sign-in methods that are on.
- The web UI's files.

These accept requests without a user, and check a secret of their own: provisioning callbacks,
webhooks, event streams, `/metrics` and remote execution nodes. `/metrics` is closed until you set
`SHEVEK_METRICS_TOKEN`.

## Outbound connections

Shevek has no telemetry, no update check and no license check. An idle install connects to its
database and to nothing else.

This was measured on a new install with no projects or schedules, over 12 minutes, which includes the
maintenance that runs every 10 minutes. The only name the server looked up was its database's, and
its only connections were to that database.

It connects elsewhere only for what you configure or start:

- **Projects:** the git server, and the Galaxy servers of the organization's credentials.
  `https://galaxy.ansible.com/` is the default one, used when a project has a `requirements.yml`.
- **Jobs:** the registry of the execution environment, pulled by the container runtime or by
  Kubernetes (`quay.io/ansible/awx-ee` by default), then what the playbook contacts.
- **Sign-in:** your LDAP, SAML, OIDC, GitHub, Google or Azure AD service.
- **Secrets:** a KMS that holds the master key, and the stores of the lookup credentials.
- **The rest:** notifications, commit statuses of webhooks, external logging, traces, event
  connectors, choice sources, remote collections, archives in object storage, and the Kubernetes API.

## Hardening checklist

1. **Use HTTPS.** Shevek serves HTTP: put it behind a proxy or an ingress that ends TLS, and set
   `SHEVEK_BASE_URL` to the `https://` address. The proxy must set `X-Forwarded-Proto: https`, or the
   session cookie lacks its `Secure` attribute. Let nothing else reach port 8052: Compose publishes
   it to the machine itself only, unless you set `SHEVEK_PUBLISH_ADDRESS`.
2. **Copy the master key** (`.env`, or the `shevek-secrets` secret) somewhere other than the
   backups. See [Secrets](secrets.md).
3. **Limit sign-in attempts** on the proxy, for `/api/login/` and for requests with an
   `Authorization: Basic` header. Shevek logs each refused password as `sign-in refused`, with the
   user name and the address, but doesn't slow down or lock an account.
4. **Use single sign-on,** and turn off local passwords (`DISABLE_LOCAL_AUTH`; superusers keep
   theirs) and basic authentication (`AUTH_BASIC_ENABLED`) if no client needs them. Otherwise, set
   password rules (`LOCAL_PASSWORD_MIN_LENGTH` and the settings after it): there are none by default.
5. **Unset `SHEVEK_ADMIN_PASSWORD`** after the first start. While it is set, each start resets the
   password of `admin` to it.
6. **Delete personal tokens** that nobody uses: they don't expire.
7. **Keep jobs away from the database** with a NetworkPolicy, or with a PostgreSQL that accepts only
   Shevek's addresses. Encrypt the connection when it leaves the machine: `sslmode=verify-full` in
   `SHEVEK_DATABASE_URL`.
8. **Set `SHEVEK_METRICS_TOKEN`** only if you collect the metrics.
9. **Pin the image** to a version, and follow the [upgrades](upgrade.md).
10. **Back up,** and try a restore. See [Backup](backup.md).
11. **List the accounts that several people use** in `SHARED_ACCOUNTS`, such as a wall screen's: they
    can't change their own password. See [Run a public demo](public-demo.md) for one that strangers
    use.
12. **Limit what runs** with [launch policies](launch-policies.md), and check which
    [secrets are hidden](secrets.md#secrets-in-job-output) in job output.
