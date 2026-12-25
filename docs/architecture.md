# Architecture

Shevek re-implements AWX: the same API, a control plane in Go that needs only PostgreSQL, and a
new web UI.

```
            ┌────────────┐   REST /api/v2 + websocket
  UI ──────▶│  API (Go)  │◀────────── awx CLI, awx.awx collection, Terraform
            └─────┬──────┘
                  │ PostgreSQL (state, LISTEN/NOTIFY)
            ┌─────▼──────┐
            │ Dispatcher │ schedules, workflows, placement by capacity
            └─────┬──────┘
         local │          │ websocket
       ┌───────▼──┐   ┌───▼──────────┐
       │ Executor │   │ Pod, or      │  ansible-runner worker,
       └──────────┘   │ remote agent │  in an execution environment
                      └──────────────┘
         output and events ──▶ batched COPY into partitioned tables
```

One binary, `shevek`, holds the server, its commands and the agent. Every replica of the server
answers the API; one of them, elected with a PostgreSQL advisory lock, dispatches the jobs.

## Decisions

| Area | Decision |
|---|---|
| Control plane | Go, one binary |
| Database | PostgreSQL only, no Redis or message broker. Work is claimed with `FOR UPDATE SKIP LOCKED`, and `LISTEN/NOTIFY` wakes the workers |
| API | AWX's `/api/v2`: its pagination, filters, `related`, `summary_fields` and launch endpoints, so the `awx` CLI, the `awx.awx` collection and the Terraform provider keep working. It reports AWX's version, 24.6.1; their own test suites run against it in CI |
| Resources | Described once as metadata, from which one engine serves lists, details, filters, permissions, history and the OpenAPI document. SQL is written by hand with pgx; there is no ORM |
| Execution | `ansible-runner` in execution environments, unchanged from AWX: `awx-ee` images and those built with `ansible-builder` work. Shevek implements ansible-runner's transmit, worker and process protocol in Go |
| Pods | A small shim in the job's pod runs `ansible-runner worker` and streams its output to the server over a connection it can reopen. Nothing reads the kubelet's logs, which is what cuts long jobs short in AWX |
| Remote nodes | An agent that dials the server over a websocket and signs in with a token, instead of Receptor: the node needs no open port |
| Job events | Written in batches with `COPY` into tables partitioned by time, with a cap on how fast one job can write. Old jobs' events can move to files, S3 or Azure Blob ([archives](backup.md#job-event-archives)) |
| Secrets | Envelope encryption: AES-256-GCM data keys, wrapped by a master key from the environment, HashiCorp Vault's transit engine or Azure Key Vault ([master key](secrets.md#master-key)) |
| Projects | git checkouts made by the server, cached by revision and shared by jobs. A project's `requirements.yml` is installed in an execution environment, and cached by its content |
| Web UI | React, TypeScript and Vite, with TanStack Query; embedded in the binary. English and French ([translations](translations.md)) |
| Images | `shevek`, the server, without Python or Ansible; and `shevek-all-in-one`, with ansible-core and ansible-runner, which runs jobs in its own container ([install](install.md)) |

## What differs from AWX in the data

- **History:** each change made through the API stores a version of the object, which the UI
  compares and restores.
- **Folders:** an organization's objects can be in folders, and a role on a folder applies to what
  it holds. AWX's clients ignore the extra `folder` field.
- **Teams in teams:** membership is resolved recursively.
- **GitOps:** an object declared in git carries `managed_by`, and edits to it are refused with a
  `409` ([GitOps](gitops.md)).
- **OIDC rules** are applied again at each login: rights a rule gave go away with the group.

[parity.md](parity.md) compares the rest, feature by feature.

## Left out on purpose

| What | Why |
|---|---|
| OAuth2 applications | Deprecated in AWX 24. Personal tokens and OIDC bearer tokens replace them |
| Receptor's mesh, hop nodes and topology view | The agent replaces them |
| Automation Analytics and subscriptions | Red Hat's services. The endpoints answer as upstream AWX's do |
| Insights projects, custom virtualenvs and isolated nodes | Removed or deprecated in AWX itself |
| Subversion projects | Not needed so far |
| A Kubernetes operator | The Helm chart covers Kubernetes installs |
| RADIUS and TACACS+ login | Rarely used |
| PagerDuty, Twilio, Grafana, IRC, Mattermost, Rocket.Chat and AWS SNS notifications | Email, webhooks, Slack and Teams cover the need |
| Running rulebooks under `ansible-rulebook` | Shevek evaluates [event rules](event-rules.md) itself and [translates rulebooks](rulebooks.md) |

## Where the code is

| Path | What |
|---|---|
| `cmd/shevek` | The server and its commands |
| `cmd/shevek-jobexec`, `internal/jobexec` | The helper that runs a job as a user of its own |
| `internal/api` | The resource engine, the router and AWX's API conventions |
| `internal/resources` | AWX's resources, and Shevek's own, on that engine |
| `internal/db` | The connection pool and the migrations |
| `internal/auth`, `internal/rbac` | Signing in, and roles |
| `internal/crypto`, `internal/kms` | Encryption of secrets, and master keys |
| `internal/jobs`, `internal/runners`, `internal/agent` | Dispatching jobs, running them, and running them elsewhere |
| `internal/eventstreams`, `internal/rules`, `internal/connectors` | Event-driven automation |
| `internal/gitops`, `internal/importer`, `internal/mcpserver` | GitOps, the import from AWX, and the MCP server |
| `ui/` | The web UI |
| `deploy/` | Compose and the Helm chart |
| `test/`, `compat/` | Integration tests, and AWX's clients' own test suites |
