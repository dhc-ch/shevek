# Shevek, an AWX-compatible automation controller

Shevek runs your Ansible playbooks from a web UI and an API: who may run what, on which hosts, when,
and what happened. It speaks [AWX](https://github.com/ansible/awx)'s API, so the `awx` CLI, the
`awx.awx` collection and the Terraform provider work with it, and it needs only one Go server and
PostgreSQL.

[Website](https://www.shevek.ch) | [Documentation](https://www.shevek.ch/docs/) | [Live demo](https://demo.shevek.ch)

![A failed job: a grid of hosts and tasks shows the three hosts that failed, with the error and what changed since the last success](docs/images/job.png)

**Status: young.** Shevek is at version 0.x, with few installs so far. What is below installs the
[latest release](https://github.com/dhc-ch/shevek/releases/latest). Database upgrades only go forward,
so back up before each.

## Why Shevek

- **It fits where AWX is.** Its API is tested nightly with
  [AWX's clients' own test suites](compat/README.md), and `shevek import-awx`
  [copies an AWX](docs/migrate-from-awx.md): users, inventories, credentials, projects, templates,
  workflows and schedules.
- **It is fast.** On the same machine, a page of 200 hosts out of 10,000 took 39 ms (AWX: 1,003 ms),
  and job events were stored 3.1 times faster. That was [one run](docs/benchmarks.md), on 2026-12-25.
- **It says why a job failed:** the hosts and tasks at a glance, and
  [what changed since the last good run](docs/reports.md).
- **It goes on after a failure:** a [workflow](docs/workflows.md#relaunching-from-where-it-stopped) from
  the step that failed, a job on the hosts that failed, or a job
  [with some values changed](docs/guide/follow-a-job.md#run-it-again).
- **It does more than AWX:**
  - a [self-service portal](docs/portal.md), with requests, approvals, quotas and deployments that
    expire;
  - [event rules](docs/event-rules.md) that react to alerts, with guardrails, and a mode that only
    shows what they would do;
  - a private [collection hub](docs/collection-hub.md);
  - [workflows](docs/workflows.md) with loops, conditions and typed outputs;
  - the history of every object, with a revert, and [GitOps](docs/gitops.md);
  - [launch policies](docs/launch-policies.md), and [secrets hidden](docs/secrets.md) in job output;
  - an [MCP server](docs/mcp.md) for assistants.

**What it does not do:** RADIUS and TACACS+ login, Receptor's mesh, a Kubernetes operator, and the
notification types other than email, webhook, Slack and Teams. [Parity](docs/parity.md) compares the
rest with AWX 24.6, feature by feature.

## Try it

To look around first, open the [live demo](https://demo.shevek.ch) and sign in as `demo`, password
`demo`. Run a job, approve a workflow's step or request a VM: nothing real is behind it. Everyone
shares the account, and its content is reset every night.

On your machine, with Docker, in an empty directory:

```sh
curl -fsSLO https://raw.githubusercontent.com/dhc-ch/shevek/main/deploy/compose/docker-compose.yml
[ -f .env ] || printf 'SHEVEK_SECRET_KEY=%s\nSHEVEK_DB_PASSWORD=%s\n' "$(openssl rand -hex 32)" "$(openssl rand -hex 16)" > .env
SHEVEK_ADMIN_PASSWORD=admin docker compose up -d --wait
docker compose exec shevek seed-demo --jobs
```

Open <http://localhost:8052> and sign in as `admin`, password `admin`. The last command adds demo
content: an organization, templates, a workflow, an event rule, and a few jobs, some of them failing
on purpose. To see the self-service portal as a colleague does, sign in as `priya`, password `demo`.

Keep `.env`: its key decrypts the stored credentials. If the log says "password authentication
failed", see [Install](docs/install.md#docker-compose). To remove everything, data included:
`docker compose down --volumes`.

**Without Docker:** from version 0.2.0, [one executable](docs/install.md#one-executable-without-docker)
runs Shevek on a Linux machine, with PostgreSQL inside it. It installs Ansible if the machine has none.

## Install it on Kubernetes

```sh
helm install shevek oci://ghcr.io/dhc-ch/charts/shevek --namespace shevek --create-namespace
kubectl -n shevek get secret shevek-secrets -o jsonpath='{.data.admin-password}' | base64 -d
kubectl -n shevek port-forward svc/shevek 8052:8052
```

That is a complete setup, PostgreSQL included, and each playbook runs in a pod of its own. Keep a copy
of the master key, which is in the same secret. For production,
[Install](docs/install.md#kubernetes-with-helm) shows how to add an ingress or use a PostgreSQL you
already have.

## Learn more

- [User guide](docs/guide/README.md): from the first job to workflows, the portal and events
- [Documentation](docs/README.md): install, upgrade, back up, and each feature
- [Configuration reference](docs/configuration.md)
- [Architecture](docs/architecture.md) and [roadmap](docs/ROADMAP.md)
- [Contributing](CONTRIBUTING.md), and [development](docs/development.md): run it from source
- [Security policy](SECURITY.md): how to report a vulnerability
- [Questions and ideas](https://github.com/dhc-ch/shevek/discussions), and
  [bugs](https://github.com/dhc-ch/shevek/issues)

Shevek is written with heavy use of AI coding assistants, directed by its maintainer. Its
tests are what to judge it by: they run against AWX itself, its clients and Kubernetes.

## License

[Apache License 2.0](LICENSE); [NOTICE](NOTICE) lists what comes from other projects.
Ansible, AWX and Red Hat are trademarks of Red Hat, Inc. Shevek is an independent project, not
affiliated with Red Hat or endorsed by it.
