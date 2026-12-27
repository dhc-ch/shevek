# Backup, restore and archives

Backing up and restoring an install, and keeping the output of old jobs outside the database.

## Backup and restore

```sh
shevek backup -o shevek.tar.gz --passphrase-file pass.txt
shevek restore --passphrase-file pass.txt shevek.tar.gz       # into an empty database
```

A backup holds the database (`pg_dump`) and, with a passphrase, the escrow of the data keys,
encrypted with it, so it restores under another master key. `restore` loads it into an empty
database, wraps the data keys with the master key configured, applies newer migrations, marks
the backed up install's nodes unavailable, and queues an update of every SCM project to rebuild
the checkouts. Manual projects' files are not in the backup.

`restore` needs the master key the backup was made under, unless it has the escrow: then the
master key configured now. With Compose, back up from the running container, and restore with
only PostgreSQL started, on a new machine or new volumes:

```sh
docker compose exec -T -e SHEVEK_BACKUP_PASSPHRASE='...' shevek shevek backup -o - > shevek.tar.gz
gzip -t shevek.tar.gz                # no output: the file is complete

docker compose up -d postgres         # a new database: no shevek has started on it
docker compose run --rm -T -e SHEVEK_BACKUP_PASSPHRASE='...' shevek restore - < shevek.tar.gz
docker compose up -d
```

On Kubernetes, back up from a replica. To restore, install a release with no replica, so its
database stays empty, and restore from a pod of the release's image and environment that runs
nothing; then give the release its replicas. A new release has a new master key: restore a
backup with the escrow (a passphrase), or install with `secretKey.existingSecret` holding the
backed up install's key. The CI `helm` job runs these commands.

**Check every backup with `gzip -t` before you rely on it**, above all before you delete the
database it came from. `kubectl exec` can lose the end of a large output and still succeed;
`gzip -t` then says `unexpected end of file`. If it does, write the backup in the pod and copy
it, which resumes when it is cut off:

```sh
pod=$(kubectl -n shevek get pod -l app.kubernetes.io/component=control -o jsonpath='{.items[0].metadata.name}')
kubectl -n shevek exec $pod -- env SHEVEK_BACKUP_PASSPHRASE='...' shevek backup -o /tmp/shevek.tar.gz
kubectl -n shevek cp --retries=10 $pod:/tmp/shevek.tar.gz shevek.tar.gz
gzip -t shevek.tar.gz && kubectl -n shevek exec $pod -- rm /tmp/shevek.tar.gz
```

```sh
kubectl -n shevek exec deploy/shevek -- env SHEVEK_BACKUP_PASSPHRASE='...' shevek backup -o - > shevek.tar.gz
gzip -t shevek.tar.gz                # no output: the file is complete

helm install shevek oci://ghcr.io/dhc-ch/charts/shevek -n shevek --create-namespace --set replicaCount=0
kubectl -n shevek get deployment shevek -o json | jq '{apiVersion: "v1", kind: "Pod",
    metadata: {name: "shevek-restore"}, spec: (.spec.template.spec | .restartPolicy = "Never"
    | .containers[0] |= (.command = ["sleep", "infinity"] | del(.args, .readinessProbe, .livenessProbe)))}' |
  kubectl -n shevek apply -f -
kubectl -n shevek wait --for=condition=Ready pod/shevek-restore --timeout 5m
kubectl -n shevek exec -i shevek-restore -- env SHEVEK_BACKUP_PASSPHRASE='...' shevek restore - < shevek.tar.gz
kubectl -n shevek delete pod shevek-restore
helm upgrade shevek oci://ghcr.io/dhc-ch/charts/shevek -n shevek --reuse-values --set replicaCount=1
```

## From the single executable

`shevek standalone` has the PostgreSQL tools it needs. Back it up while it runs, as the user that runs
it, and restore into a new data folder:

```sh
shevek standalone backup -o shevek.tar.gz --passphrase-file pass.txt
shevek standalone --data /srv/shevek restore --passphrase-file pass.txt shevek.tar.gz
shevek standalone --data /srv/shevek
```

To leave it for a PostgreSQL of yours, Compose or Kubernetes, restore the same backup there, as above.
Without a passphrase, the new install needs the old one's key: the file `secret-key` of the data folder,
as `SHEVEK_SECRET_KEY`.

## Job event archives

A finished job's events stay in the database for `JOB_EVENTS_HOT_DAYS` (14), then become one
compressed file per job. Viewing the output of an archived job reads it back for a day.
Archives are kept in the database by default; to keep the database small, put them in object
storage (Settings, Jobs, or `/api/v2/settings/jobs/`):

| Setting | S3 or S3-compatible | Azure Blob Storage |
|---|---|---|
| `JOB_EVENTS_ARCHIVE_STORAGE` | `s3` | `azure_blob` |
| `JOB_EVENTS_ARCHIVE_BUCKET` | the bucket (it must exist) | the container (it must exist) |
| `JOB_EVENTS_ARCHIVE_ENDPOINT` | empty for AWS; else the service's URL, such as `https://minio.example.com:9000` | `https://<account>.blob.core.windows.net/` |
| `JOB_EVENTS_ARCHIVE_REGION` | the region (else `AWS_REGION`, else `us-east-1`) | |
| `JOB_EVENTS_ARCHIVE_CREDENTIAL` | an Amazon Web Services credential (access key), or empty: AWS's default chain (environment, shared files, EKS web identity, instance role) | a Microsoft Azure Resource Manager credential (service principal), or empty: `AZURE_STORAGE_CONNECTION_STRING`, else Azure's default chain (environment, workload identity, managed identity) |

Objects are named `<prefix><INSTALL_UUID>/<job id>.jsonl.gz` (`JOB_EVENTS_ARCHIVE_PREFIX`,
`job-events/` by default), so several installs can share a bucket. Archives made before a change
stay readable where they are, and deleting a job deletes its object at the next archive run
(every 10 minutes). A backup holds the database only: archives in object storage are not in it, so keep
the bucket's own backups or versioning.
