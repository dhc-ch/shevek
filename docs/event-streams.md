# Event streams and connectors

How events reach Shevek: other systems post them to a stream, or a connector fetches them. [Event rules](event-rules.md) act on them.

## Event streams

An event stream takes events that outside systems post: Alertmanager or Grafana alerts, GitHub
or GitLab webhooks, ServiceNow records, CloudEvents, or any JSON. It stores each one as a
CloudEvent in the event log, where rules read them (roadmap M14). To create one, post to
`/api/v2/event_streams/` with these fields:

| Field | What it sets |
|---|---|
| `organization`, `name` | The stream's organization, and a name unique in it. Organization admins manage the organization's streams; the roles `EventStream Admin` and `EventStream Read` give one stream. |
| `stream_type` | What the sender posts: `cloudevents`, `generic` (any JSON), `alertmanager`, `grafana`, `github`, `gitlab` or `servicenow`. |
| `credential` | How the sender authenticates: a credential of one of the event stream types below, which you may use. |
| `retention_days` | How long the log keeps the stream's events, 7 by default. |
| `max_payload_bytes` | The largest request the stream takes, 1 MiB by default, at most 25 MiB. |
| `rate_limit` | Events per minute, on each node, 6000 by default; 0 for no limit. A minute's events may arrive at once. |
| `test_mode` | Keep and show the events, but hide them from rules. |
| `mapping` | For `generic` streams, JSONPaths to the event's `id`, `type`, `source`, `subject` and `time` in the body, such as `{"id": "$.alert.id"}`. |
| `additional_data_headers` | Request headers each event keeps, separated by commas, such as `X-Request-Id`. Each becomes an attribute of the event, named in lowercase letters and digits (`event.xrequestid` in a rule). `Authorization`, `Proxy-Authorization` and `Cookie` are never kept. In the UI, it's the form's **Request headers** section. |

The answer's `receiver_url` is where the sender posts: `<TOWER_URL_BASE>/api/v2/event_streams/<uuid>/post/`.
The UUID is not a secret, the credential is. The stream's events are at
`/api/v2/event_streams/N/events/`, and every stream you can see at `/api/v2/stream_events/`.

### Senders' credentials

The receiver never signs in a user: it checks the stream's credential only. Its secrets are
encrypted as every credential's and can come from a secret lookup. Neither they nor the headers
that carry them are stored with the events.

| Credential type | The sender sends |
|---|---|
| HMAC Event Stream | A signature of the body with the secret, in `http_header_key` (`X-Hub-Signature-256` by default). `hash_algorithm` is `sha256` (default), `sha512` or `sha1`; `signature_encoding` `hex` (default) or `base64`; `signature_prefix` is what comes before it (`sha256=` by default). |
| GitHub Event Stream | GitHub's `X-Hub-Signature-256` with the webhook's secret. |
| GitLab Event Stream | GitLab's `X-Gitlab-Token`. |
| Token Event Stream | `Authorization: Bearer <token>`, or the token alone in `http_header_key`. |
| Basic Event Stream | `Authorization: Basic` with the username and password. |
| mTLS Event Stream | A client certificate the credential's CA signs, with `subject` (optional) as its common name, a SAN or its whole DN. |
| OIDC Event Stream | `Authorization: Bearer <token>`: a JWT the `issuer` signs, for the `audience`, whose claims meet `claims` (optional). |

Shevek does not end TLS itself, so a proxy in front of it checks the client certificate and
passes it on in a header. Shevek reads that header only from the addresses in
`EVENT_STREAM_TRUSTED_PROXIES` (Settings, System, "Event streams"): without one, mTLS streams
refuse every request. `EVENT_STREAM_CLIENT_CERT_HEADER` names the header,
`X-Forwarded-Client-Cert` by default. It takes Envoy's and Istio's `X-Forwarded-Client-Cert`
(the last element, the one the closest proxy added), URL-encoded PEM (ingress-nginx's
`$ssl_client_escaped_cert`, as `Ssl-Client-Cert`), or base64 DER (Traefik). Make the proxy
replace the header a client sends, not add to it: a client at a listed address can pass any
certificate it likes.

`claims` is a [CEL](https://cel.dev) condition on the token's claims, such as
`claims.repository == "org/app" && claims.ref == "refs/heads/main"` for GitHub Actions' tokens
(`issuer` `https://token.actions.githubusercontent.com`). A claim it names that the token lacks
makes it false. Shevek fetches the issuer's discovery document and keys through the same
checks as secret lookups: an issuer on loopback, a link-local address or a cloud metadata
service needs an entry in `EVENT_STREAM_ALLOWED_LOCAL_ADDRESSES`.

### What a stream answers

| Status | When |
|---|---|
| `202` | The events are stored. The body lists each one's ID, source and `sequence` in the stream, and whether it was a `duplicate`. |
| `400` | The body is not what the stream's type takes, or an event has no ID, source or type. |
| `401`, `403` | The credentials are wrong or missing (`401`), or an OIDC token's claims don't meet the condition (`403`). |
| `404` | No stream has this UUID. |
| `413` | The request is larger than `max_payload_bytes`, or has more events than `rate_limit`. |
| `415` | The content type is not one the stream's type takes. |
| `429` | The stream's rate limit is reached; `Retry-After` says when to try again. |
| `503` | The database or an OIDC issuer cannot be reached. Nothing is stored: send again. |

A sender that gets anything but `202` can send the same request again. An event whose ID the
stream already has, from the same source, is dropped and answered as a duplicate, for as long as
the stream keeps its events. Where each event's ID comes from:

- **CloudEvents**: its `id`, in binary mode (`Ce-*` headers), structured mode
  (`application/cloudevents+json`) or batch mode (`application/cloudevents-batch+json`).
  `traceparent` and `tracestate` are kept as extensions.
- **Alertmanager and Grafana**: one event per alert of the group, with the ID
  `<fingerprint>/<startsAt>/<status>` and the type `alert.firing` or `alert.resolved`. A group
  sent again is dropped; an alert that resolves is a new event.
- **GitHub**: `X-GitHub-Delivery`, with the type `github.<X-GitHub-Event>`.
- **GitLab**: `Idempotency-Key`, else `X-Gitlab-Event-UUID`, with the type
  `gitlab.<event>`, such as `gitlab.merge_request`.
- **ServiceNow**: `<sys_id>/<sys_mod_count>`, else `<sys_id>/<sys_updated_on>`, one event per
  record of an object, an array or a `result`.
- **Generic**: `Idempotency-Key`, `X-Request-Id` or `X-Delivery-Id`, else the mapping's `id`,
  else a new ID: without one, every request is a new event. The type is `X-Event-Type`, else the
  mapping's, else `generic`.

### Alertmanager

Create a stream of the type `alertmanager` with a Token Event Stream credential, and point a
receiver at its `receiver_url`:

```yaml
receivers:
  - name: shevek
    webhook_configs:
      - url: https://shevek.example.com/api/v2/event_streams/<uuid>/post/
        send_resolved: true
        max_alerts: 0
        http_config:
          authorization:
            type: Bearer
            credentials_file: /etc/alertmanager/shevek-token
```

Alertmanager sends the group again at each `repeat_interval`; Shevek keeps each alert once per
start and status.

### GitHub

Create a stream of the type `github` with a GitHub Event Stream credential whose secret you
choose. In the repository's or organization's Settings, Webhooks, add a webhook:

1. **Payload URL**: the stream's `receiver_url`.
2. **Content type**: `application/json` (`application/x-www-form-urlencoded` works too).
3. **Secret**: the credential's secret.
4. Choose the events to send.

GitHub's redelivery of a delivery has the same `X-GitHub-Delivery`, so it is a duplicate.

### Retention and test mode

The event log is partitioned by day, like job events. The management job
**Cleanup Event Streams** (`cleanup_event_streams`, daily by default) drops the days older than
every stream's retention, then deletes each stream's events older than its own, and the events
of deleted streams. It cleans up the rules' [decisions](event-rules.md#decisions) too. With `dry_run` it says
what it would delete.

In test mode a stream's events are logged and shown with `test_mode: true`, but rules don't see
them, then or after the stream leaves test mode. The rules read each stream's log from a
position of their own.

### Streams in the UI

**Events, Event streams** in the navigation lists the streams you can see. A stream's page has
these tabs:

- **Events**: the stream's latest events, newest first, refreshed every 3 seconds while **Live**
  is on. Open an event to see its data. **Open the event and its decisions** shows the event's
  page, with what each rule decided on it.
- **Setup**: the receiver URL, the credential and the stream's limits, and how to point a sender
  at it: an Alertmanager receiver, a GitHub or GitLab webhook, or `curl` for a token or basic
  credential. **Turn on test mode** and **Leave test mode** switch test mode.
- **Access**: the stream's roles.

A stream created on the page starts in test mode, so that you can set up its sender and
[write rules against its events](event-rules.md#writing-a-rule-against-real-events) before any rule acts on
them.

## Event connectors

An event connector reads events from a system that doesn't post them, such as a Kafka topic, and
posts them to an event stream (roadmap M14-06). It runs an
[`ansible.eda`](https://github.com/ansible/event-driven-ansible) source plugin, or any plugin
with the same interface (`async def main(queue, args)`), without `ansible-rulebook` or Java. A
connector runs where jobs run, in an image that has the plugin's collection and the Python
packages it imports, such as a decision environment.

To create a connector, post to `/api/v2/event_connectors/` with these fields:

| Field | What it sets |
|---|---|
| `organization`, `name` | The connector's organization, and a name unique in it. Organization admins manage the organization's connectors; the roles `EventConnector Admin` and `EventConnector Read` give one connector. |
| `event_stream` | The stream of the organization that the connector posts to. Setting it takes the right to change the stream (`EventStream Admin`): the connector posts with a token of its own, not the stream's credential. |
| `source` | The plugin, by its full name, such as `ansible.eda.kafka`. `eda.builtin.` names are looked up in `ansible.eda`. |
| `args` | The plugin's arguments, as a rulebook's source gives them. |
| `filters` | Event filters applied in order, as a rulebook's: `[{"ansible.eda.json_filter": {"exclude_keys": ["password"]}}]`. |
| `credentials` | The IDs of credentials whose injectors configure the plugin ([Credentials](#a-connectors-credentials)). Adding one takes the right to use it. |
| `execution_environment` | The image the connector runs in, such as a decision environment. Empty: the default execution environment. |
| `instance_group` | Where the connector runs: an instance group of execution or hybrid nodes, or a container group. Empty: the `default` group. Setting it takes the right to use the group. |
| `python` | The Python interpreter. Empty: the interpreter of `ansible-rulebook` if the image has it, else `python3`. |
| `enabled` | Whether the connector runs. `false` stops it. |
| `restart_policy`, `restart_delay`, `max_restarts` | When it starts again after it stops ([Restarts](#restarts)). |
| `buffer_size` | The events it holds while Shevek is unreachable, 1000 by default. |

A connector's events have its URL as their `source` (`/api/v2/event_connectors/N/`), the
plugin's name as their `type`, and the plugin's event, with its `meta`, as their `data`. A rule
selects them with `event.type == "ansible.eda.kafka"`, for example.

### Where a connector runs

The leader places each enabled connector on one node at a time, the node of its group that runs
the fewest connectors:

- **An execution node:** a control node starts it through the node's agent, in the agent's
  runtime: podman or docker in the connector's image, or `none`, the node's own Python.
- **A hybrid node:** the node runs it itself, in `SHEVEK_CONTAINER_RUNTIME`, as its jobs. With
  `none`, the Helm chart's setting, the node's Python must find the collection
  (`ANSIBLE_COLLECTIONS_PATH`): on Kubernetes, put connectors in a container group instead.
- **A container group:** a control node starts a pod, `event-connector-<id>-...`, labelled
  `shevek-event-connector-id`, from the group's pod spec with the connector's image.

Shevek sends the runner, a Python script that uses only the standard library, each time the
connector starts, as it sends its job helper to pods: you install nothing but the collection.
The runner needs Python 3.9 or later. It posts to Shevek at:

- On an execution node, the URL its agent connects to.
- On a hybrid node with `none`, `SHEVEK_INTERNAL_URL`, else the node's own `SHEVEK_LISTEN`
  address.
- In a container on a hybrid node, or in a pod, `SHEVEK_SERVICE_URL`, else `SHEVEK_BASE_URL`.

Each placement has its own token. When the connector moves, stops, is turned off or changed,
Shevek revokes the token: a runner left on a node that Shevek lost gets `401` from the stream
and exits, so that two copies never post at once. When the execution node of a connector stops
being ready, or its control node sends no heartbeat for 2 minutes, the leader moves the
connector to another node, whatever its restart policy. A control node that stops hands its
connectors back as it shuts down: the leader places them on another node at once, and passes
over the stopped node until it sends a heartbeat again.

### Restarts

| `restart_policy` | The connector starts again when |
|---|---|
| `on-failure` (default) | Its plugin fails, or its runner exits with an error. |
| `always` | It stops for any reason, the plugin's end included. |
| `never` | Never: it stays `completed` or `failed`. |

The first restart waits `restart_delay` seconds, 5 by default; each restart in a row doubles the
wait, up to 64 times the delay. After `max_restarts` restarts in a row (0 for no limit), the
connector stays `failed`. A run of 10 minutes resets the count. To start a stopped connector
again, post to `/api/v2/event_connectors/N/restart/`. A change to a running connector's
configuration restarts it with the new configuration.

### Buffering through an outage

The plugin's events go to a queue of `buffer_size` events. The runner posts them to the stream
in batches of up to 100, as a CloudEvents batch, and takes them off the queue once Shevek has
answered `202`. While Shevek is unreachable or answers `429` or `5xx`, the runner keeps the
events and posts them again, after `Retry-After` or a backoff from 1 to 30 seconds. When the
queue is full, the plugin waits: the Kafka source stops reading, and its consumer group's
offset keeps the rest of the topic. Each event's ID is its `meta.uuid`, which the Kafka source
derives from the message's topic, partition and offset, so an event posted twice is stored once.
The stream drops events it refuses (`400`, `413`) one at a time; `stats.rejected` counts them.

### A connector's credentials

A connector takes credentials of any type with injectors, built-in or custom:

- `env` injectors set the plugin's environment, inside the runner: never on a command line.
- `extra_vars` injectors become the plugin's arguments, unless `args` sets them.
- `file` injectors write files that only the runner's user can read. Name them with
  `{{ eda.filename }}` (or `{{ tower.filename }}`), as EDA's controller does.

The runner never logs its arguments, its environment or its token.

### Kafka example

To read a Kafka topic over SASL and TLS into a stream:

1. Create a credential type for the broker's login:

   ```sh
   awx credential_types create --name "Kafka SASL" --kind cloud \
     --inputs '{"fields": [{"id": "username", "label": "Username"},
       {"id": "password", "label": "Password", "secret": true},
       {"id": "ca", "label": "CA certificate", "multiline": true}]}' \
     --injectors '{"extra_vars": {"sasl_plain_username": "{{ username }}",
       "sasl_plain_password": "{{ password }}", "cafile": "{{ eda.filename }}"},
       "file": {"template": "{{ ca }}"}}'
   ```

2. Create a credential of that type with the login and the CA certificate.
3. Create an execution environment for an image with `ansible.eda` and the packages its Kafka
   source imports: `aiokafka`, `aiohttp`, `fastavro` and `PyYAML`. The decision environment
   `quay.io/ansible/ansible-rulebook:v1.3.2` lacks `fastavro`; to add it, build on it:

   ```dockerfile
   FROM quay.io/ansible/ansible-rulebook:v1.3.2
   RUN python3.12 -m pip install --user fastavro==1.13.1
   ```

4. Create the connector:

   ```sh
   curl -u admin -H 'Content-Type: application/json' https://shevek.example.com/api/v2/event_connectors/ -d '{
     "name": "orders", "organization": 1, "event_stream": 4,
     "source": "ansible.eda.kafka",
     "args": {"host": "kafka.example.com", "port": 9093, "topic": "orders", "group_id": "shevek",
              "offset": "earliest", "security_protocol": "SASL_SSL", "sasl_mechanism": "SCRAM-SHA-512"},
     "filters": [{"ansible.eda.json_filter": {"exclude_keys": ["card_number"]}}],
     "credentials": [12], "execution_environment": 3, "instance_group": 2}'
   ```

5. Check `status` on `/api/v2/event_connectors/N/`: `starting`, then `running`. Its events are at
   `/api/v2/event_streams/4/events/`.

### Status and log

| `status` | Meaning |
|---|---|
| `pending` | Waiting for a node; `status_explanation` says why, such as no node of its group being up. |
| `starting`, `running` | Placed on `execution_node`, watched by `controller_node`. |
| `restarting` | Stopped; starts again at `next_start`. |
| `stopped` | Turned off. |
| `completed`, `failed` | Ended and not restarted; `status_explanation` says why. |

`stats` is what the runner last reported, every 5 seconds: events `sent`, `buffered`,
`dropped` and `rejected`, `retries`, and whether Shevek is `unreachable`. Each run, the last 20
of each connector, is at `/api/v2/event_connectors/N/runs/`, with its node, exit code (`1`: the
plugin failed; `2`: the runner couldn't start it, such as a plugin not found; `3`: Shevek
refused its token), its explanation and the last 64 KiB of its log. A connector has version
history, `used_by`, and GitOps documents of kind `EventConnector` ([GitOps](gitops.md)).
