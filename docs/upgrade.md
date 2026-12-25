# Upgrade Shevek

1. **Back up** (`shevek backup`, see [Backup and restore](backup.md#backup-and-restore)). Migrations only go forward:
   to go back to a previous version, restore the backup taken before the upgrade.
2. **Upgrade**:
   - Compose: `git pull` (or a new image tag), then `docker compose up -d --build`. The new
     container applies the migrations as it starts.
   - Helm: `helm upgrade shevek oci://ghcr.io/dhc-ch/charts/shevek --version <new>
     --reuse-values` (or `deploy/helm/shevek` with the new image tag). A Job applies the
     migrations, then the replicas roll.
   - Binary: replace it, then restart each node. The first to start migrates; the others wait
     on the migration lock.
3. **Upgrade the remote agents** together with the server: they speak the same version of its protocol.
4. Check the version with `shevek version` on each node, or in the UI's About dialog (`shevek` in
   `GET /api/v2/config/`), and `shevek list-instances` (every node back). `GET /api/v2/ping/`
   reports the AWX API version Shevek answers to, 24.6.1, whatever Shevek's own.

Jobs running on a node that stops are failed when it starts again ("Task was marked as running
at system start up"), and jobs of a node that never comes back are reaped, as in AWX. Workflow
jobs keep running.
