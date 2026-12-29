# High availability

Run two or more control nodes on one database:

- each with a unique `SHEVEK_NODE_NAME`, and an `SHEVEK_INTERNAL_URL` the others reach (the
  Helm chart sets both from the pod);
- the same master key configuration, and the same `SHEVEK_BASE_URL`;
- behind a load balancer: any node serves the API, the UI and websockets, with health checks
  on `/api/v2/ping/`. No session affinity is needed; live job events reach viewers on every
  node.

One node at a time dispatches jobs, by a database lock; when it stops, another takes over. Each
node runs jobs up to its capacity. Instance groups choose where jobs run: AWX's membership
policies, `max_concurrent_jobs` and `max_forks`. `shevek list-instances` shows the nodes,
their groups and heartbeats.

A node that is stopped, as each replica is in an upgrade, says so at once: it becomes
**unavailable** and gets no more jobs. Those it is running go on for as long as its process is left
running.

A control node sends a heartbeat every 15 seconds. When one has been silent for 2 minutes, the
dispatching node fails the jobs it was running and marks it lost, as AWX does: **unavailable**,
with no capacity, so its groups' capacity drops. Its next heartbeat makes it ready again. Jobs that
a stopped or lost node had not started yet run on another one. With
`SHEVEK_AUTO_DEPROVISION_INSTANCES=true` a lost node is deleted instead, once its jobs have
failed, and the group policies apply again. A node deleted that way registers again if it
comes back. The Helm chart turns this on (`autoDeprovisionInstances`), because each rollout's
pods have new names. A node provisioned with `shevek provision-instance` that has not started
yet is never lost.

Remote execution nodes run `shevek agent`, which dials back to the control plane: no inbound
port, any node can take its connection. Container groups run each job in a pod.

The database is the one shared piece: use a PostgreSQL with failover, such as a managed
service, Patroni or CloudNativePG. Nodes reconnect when it comes back.

While the database is away, nothing starts, but the playbooks that are running go on. Their output
and their result wait in their node's memory, and are saved once the database answers. A job keeps up
to 32 MB of output this way: past that, the rest is lost, and a job that succeeds ends in error. A job
that was only starting, or a project or inventory update, can fail, as it needs the database while it
runs. After an outage, each node has 30 seconds to send a heartbeat before the dispatching node fails
its jobs.
