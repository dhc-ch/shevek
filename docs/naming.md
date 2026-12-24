# Names

Shevek was called awxnext until December 2026. Its earlier history and issues are in
[damhau/awxnext](https://github.com/damhau/awxnext).

| Was | Is |
|---|---|
| awxnext, AWX Next (the product) | Shevek in prose, `shevek` in code and commands |
| `github.com/damhau/awxnext` | `github.com/dhc-ch/shevek` |
| `awxnext`, `awxnext-jobexec`, `awxbench` | `shevek`, `shevek-jobexec`, `shevekbench` |
| `AWXNEXT_*` environment variables | `SHEVEK_*` |
| `AWXBENCH_PASSWORD` | `SHEVEKBENCH_PASSWORD` |
| `awxnext_*` metrics, `awxnext.*` trace attributes, the OpenTelemetry service `awxnext` | `shevek_*`, `shevek.*`, `shevek` |
| `ghcr.io/damhau/awxnext-all-in-one` | `ghcr.io/dhc-ch/shevek-all-in-one` |
| `ghcr.io/damhau/awxnext` | `ghcr.io/dhc-ch/shevek`, now with git, ssh and the PostgreSQL tools |
| `ghcr.io/damhau/charts/awxnext` | `ghcr.io/dhc-ch/charts/shevek` |
| `/var/lib/awxnext`, `/var/lib/awxnext-agent` | `/var/lib/shevek`, `/var/lib/shevek-agent` |
| the images' user `awx`, the job users `awxjobN` | `shevek`, `shevekjobN` |
| Compose's service, database and user `awxnext`, volume `awxdata` | `shevek`, volume `shevekdata` |
| `X-Awxnext-Proxied`, `awxnext-*` Kubernetes labels, containers and volumes | `X-Shevek-Proxied`, `shevek-*` |
| the CloudEvents extension `awxnextdepth` | `shevekdepth` |
| `awxnext` in `/api/v2/config/`, `deployment_type` of EDA's API, the MCP server's name | `shevek` |
| the origin `awxnext` of collection signatures | `shevek` |
| `awxnext:*` in the browser's storage | `shevek:*` |

Nothing of awxnext is supported: there are no aliases, and Shevek can't read its databases or
backups. Install Shevek on an empty database.

## What keeps its name

What refers to AWX: `import-awx`, `AWX_DATABASE_URL`, `AWX_SECRET_KEY`, the settings named as
AWX's, the `awx.awx` collection, and the AWX version the API reports.

`make old-name` fails when the old name comes back. `.old-name-allowed` lists where it may stay.
