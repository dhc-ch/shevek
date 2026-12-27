# Upgrade Shevek

Read the [changelog](../CHANGELOG.md) of each version between yours and the new one first.

1. **Back up** (`shevek backup`, see [Backup and restore](backup.md#backup-and-restore)). Migrations only go forward:
   to go back to a previous version, restore the backup taken before the upgrade.
2. **Upgrade**:
   - Compose: `docker compose pull` (or a new `SHEVEK_IMAGE_TAG`), then `docker compose up -d`. The new
     container applies the migrations as it starts.
   - Helm: `helm upgrade shevek oci://ghcr.io/dhc-ch/charts/shevek --version <new>
     --reuse-values` (or `deploy/helm/shevek` with the new image tag). A Job applies the
     migrations, then the replicas roll.
   - One executable (`shevek standalone`): replace it, then start it again. It brings its own
     PostgreSQL, and Ansible, up to date.
   - Binary: replace it, then restart each node. The first to start migrates; the others wait
     on the migration lock.
3. **Upgrade the remote agents** together with the server: they speak the same version of its protocol.
4. Check the version with `shevek version` on each node, or in the UI's About dialog (`shevek` in
   `GET /api/v2/config/`), and `shevek list-instances` (every node back). `GET /api/v2/ping/`
   reports the AWX API version Shevek answers to, 24.6.1, whatever Shevek's own.

Jobs running on a node that stops are failed when it starts again ("Task was marked as running
at system start up"), and jobs of a node that never comes back are reaped, as in AWX. Jobs that
had not started run afterwards, and workflow jobs keep running.

## Versions

Version numbers follow [SemVer](https://semver.org). While Shevek is at 0.x:

| | A patch release (0.1.0 to 0.1.1) | A minor release (0.1 to 0.2) |
|---|---|---|
| What it brings | Fixes | Features, and changes that can need work from you |
| AWX's API (`/api/v2`) | Stays compatible with AWX's clients | Stays compatible with AWX's clients |
| Shevek's own endpoints, settings and chart values | Don't change | Can change: the changelog says what to do |
| Database | Can add migrations | Can add migrations |

You can upgrade from any earlier release directly, without the ones between. Fixes go into the next
release only: older ones aren't patched.

A release candidate (`0.1.0-rc.1`) is for testing. `latest` and `helm install` without a version never
pick one.
