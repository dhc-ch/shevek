# Changelog

What changes for the people who install, use or call Shevek. [Versions](docs/upgrade.md#versions)
says what a version number promises.

## 0.3.0 - unreleased

Nothing yet.

## 0.2.2 - 2026-12-29

- **Fixed:** jobs survive an outage of the database, such as a restart or a failover of PostgreSQL.
  [What happens during one](https://github.com/dhc-ch/shevek/blob/main/docs/high-availability.md). Before:
  - a job that ended during the outage stayed "running" until Shevek restarted, and could hold back the
    next jobs of its template;
  - after more than 2 minutes, a job could be failed with "Job terminated due to node loss" while its
    playbook was still running, then finish a second time, with its notifications;
  - the output of the outage was lost, and a job that succeeded ended in error.
- **Fixed:** a job that has a final status keeps it. A job failed because its node was lost no longer
  becomes successful if that node comes back.

## 0.2.1 - 2026-12-27

- **Fixed:** a job launched in the 2 minutes after a replica stopped, as in each upgrade in Kubernetes,
  could be sent to that replica and fail with "Job terminated due to node loss". A node that stops now
  says so, and a job that a stopped or lost node had not started runs on another one. While you upgrade
  from 0.1.0 or 0.2.0, whose nodes don't say so, such a job can wait 2 minutes, then runs.

## 0.2.0 - 2026-12-27

- **One executable, without Docker or a database to install:** `shevek standalone`, from the release's
  Linux archive, runs Shevek with a PostgreSQL that is inside it, and installs Ansible if the machine
  has none. [How to install it](https://github.com/dhc-ch/shevek/blob/main/docs/install.md#one-executable-without-docker).
- **Relaunch a workflow from where it stopped:** the steps that succeeded aren't run again, and what they
  published is there for the next ones.
  [How it works](https://github.com/dhc-ch/shevek/blob/main/docs/workflows.md#relaunching-from-where-it-stopped).
- **Relaunch a job with changes:** **Relaunch with changes**, on a finished job or workflow, opens the
  launch form filled in with the values it ran with. In the API, a relaunch takes the fields of a launch:
  those that the template doesn't ask for, which were ignored, are now refused.
  [How it works](https://github.com/dhc-ch/shevek/blob/main/docs/api.md#relaunch-with-changes).
- **As in AWX,** the job of a step can't be deleted while its workflow runs.
- **Fixed:** a template whose own variables include `ansible_*` ones can be launched from the launch
  form when it asks for variables. Jinja in a template's own variables works there too, and in a
  relaunch: before, it reached the playbook as plain text.
- **Fixed:** relaunching a job needs the right to use the credentials chosen when it was launched, as
  launching with them does, and as in AWX. Those of its template still come with the template.
- **Fixed:** relaunching a workflow checks the launch policies, as launching it does. A policy can now
  refuse a relaunch that went through before.
- **Fixed:** the all-in-one image's jobs no longer start with a warning about DSA keys, which the latest
  version of a Python library prints.
- **Fixed:** a job stops and says why when Shevek can't read something it needs: its credentials,
  its instance group, its launch passwords or its project's files. Before, it could go on without
  it, and a job of a container group could run on the server's own node. What a job can do without,
  such as saving a host's facts, is logged when it fails.

## 0.1.0 - 2026-12-26

The first release. Shevek does what AWX 24.6 does, apart from the gaps that
[parity.md](https://github.com/dhc-ch/shevek/blob/main/docs/parity.md) lists, and adds a self-service
portal, event rules, a collection hub, launch policies, GitOps and an MCP server.

- **Images** for amd64 and arm64: `ghcr.io/dhc-ch/shevek` and `ghcr.io/dhc-ch/shevek-all-in-one`.
- **Helm chart:** `oci://ghcr.io/dhc-ch/charts/shevek`.
- **Linux binaries** for amd64 and arm64, attached to the GitHub release.
- **Signatures:** the images, the chart and the binaries' checksums are signed.
  [How to verify them](https://github.com/dhc-ch/shevek/blob/main/docs/verify.md).

To start, read [Install](https://github.com/dhc-ch/shevek/blob/main/docs/install.md). To leave AWX,
read [Migrate from AWX](https://github.com/dhc-ch/shevek/blob/main/docs/migrate-from-awx.md).
