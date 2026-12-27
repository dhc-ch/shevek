# Changelog

What changes for the people who install, use or call Shevek. [Versions](docs/upgrade.md#versions)
says what a version number promises.

## 0.2.0 - unreleased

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
