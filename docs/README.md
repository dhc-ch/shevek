# Documentation

To use the web UI, read the [user guide](guide/README.md). These pages are about running Shevek, and
about each feature in detail.

## Run Shevek

- [Install](install.md): Docker Compose, Kubernetes with Helm, or one executable with PostgreSQL inside
- [Verify a release](verify.md): its signatures, provenance and SBOMs
- [Upgrade](upgrade.md), and what a version number promises
- [Migrate from AWX](migrate-from-awx.md)
- [High availability](high-availability.md)
- [Backup, restore and archives](backup.md)
- [Security](security.md): the trust model, and a hardening checklist
- [Secrets](secrets.md): the master key, secret stores, and secrets in job output
- [Settings](settings.md): the settings pages
- [Configuration reference](configuration.md): every environment variable and setting
- [Job isolation](job-isolation.md): what separates the jobs of one container
- [Instances and capacity](instances.md)
- [Observe](observe.md): metrics, traces and logs
- [Run a public demo](public-demo.md): an instance that strangers try, with an account they share

## Use its features

- [Workflows](workflows.md): conditions, loops, typed outputs, and going on from where one stopped
- [Surveys](surveys.md): choices from inventories, git and APIs, and conditional questions
- [Self-service portal](portal.md): requests, approvals, quotas and deployments
- [Event streams and connectors](event-streams.md) and [event rules](event-rules.md)
- [Rulebooks and EDA's API](rulebooks.md): coming from Event-Driven Ansible
- [Collection hub](collection-hub.md): a private Galaxy
- [GitOps](gitops.md): objects declared in a git repository
- [Signed projects](projects.md)
- [API and commands](api.md): relaunching with changes, importing an inventory file
- [Launch policies](launch-policies.md): what may be launched, when and by whom
- [Notifications](notifications.md)
- [Changes, drift and reports](reports.md)
- [Assistants (MCP)](mcp.md)
- [rvav sources](rvav.md)

## Compare it with AWX

- [Parity](parity.md), feature by feature
- [Benchmarks](benchmarks.md)

## Work on it

- [Architecture](architecture.md)
- [Development](development.md): run from source, tests and CI
- [Roadmap](ROADMAP.md) and [history](history/README.md)
- [Translations](translations.md)
- [Security scanning](security-scanning.md)
- [Names](naming.md) changed from the first project

## Licenses and trademarks

Shevek is under the [Apache License 2.0](../LICENSE). [NOTICE](../NOTICE) lists what comes from other
projects, and where the images keep the license texts. Ansible, AWX and Red Hat are trademarks of Red
Hat, Inc. Shevek is an independent project, not affiliated with Red Hat or endorsed by it.
