# Development

## Run from source

Needs Go, Node 22 (or 20.19+), PostgreSQL and, to run jobs, ansible-runner on the PATH.

```sh
make dev-db                     # local PostgreSQL (or point SHEVEK_DATABASE_URL at your own)
make ui build                   # web UI, then the binary that embeds it
SHEVEK_DEV=1 ./bin/shevek createsuperuser --username admin --password admin
export SHEVEK_CONTAINER_RUNTIME=none SHEVEK_PROJECTS_ROOT=~/.local/share/shevek/projects SHEVEK_JOBS_ROOT=~/.local/share/shevek/jobs
make run                        # http://localhost:8052
```

`make ui-dev` serves the UI with hot reload on http://localhost:5173 against the server
on :8052. `uv run --no-project scripts/seed-demo.py --jobs` fills it with demo content.

Before you send a change, read [Contributing](../CONTRIBUTING.md).

## Tests

```sh
make test        # vet + the short suite (go test -short), about 30 s
make test-full   # vet + every test, with the race detector
make lint        # the Go linters (.golangci.yml)
make test-ui lint-ui   # UI typecheck, unit tests and ESLint, after npm ci in ui/
```

The integration tests use the PostgreSQL server in `SHEVEK_TEST_DATABASE_URL`, or start a
throwaway PostgreSQL 16 when it isn't set (its binaries are downloaded once from Maven Central
into the user cache directory). The short suite skips the slow tests (`slow(t)` in `test/`):
those that run jobs with ansible-runner, and a few others. In the full suite, job tests run only
when `ansible-runner` is on the PATH, and the object storage tests when
`SHEVEK_TEST_S3_ENDPOINT` (MinIO) and `SHEVEK_TEST_AZURITE_BLOB_ENDPOINT` (Azurite) are set.

The PostgreSQL inside `shevek standalone` is embedded with the build tag `standalone` only. To work on
it, build PostgreSQL first (it needs a C compiler and ICU's headers):

```sh
scripts/postgres-bundle.sh build out && cp out/postgres.tar.xz internal/standalone/
go test -tags standalone ./internal/standalone
CGO_ENABLED=0 go build -tags standalone -o bin/shevek ./cmd/shevek
SHEVEK_TEST_STANDALONE_BIN=$PWD/bin/shevek go test ./test/standalone
```

CI runs in tiers:

| Workflow | When | What |
|---|---|---|
| `ci.yml` | each push to `main` and each PR | gofmt, vet, the linters, the licenses of the dependencies, the short suite, the UI's typecheck, unit tests and build, every action pinned to a commit; on `main`, then starts both images and publishes them as `main-<commit time>-<commit>`, and the chart's pre-release |
| `helm.yml` | pushes to `main` and PRs that change the chart, the Dockerfile, the agent or the Ansible runner | the Helm chart in kind: a job in a container group, upgrade, backup and restore |
| `compose.yml` | pushes to `main` and PRs that change Compose, the Dockerfile or the job helper | the all-in-one image with Compose: jobs as job users |
| `standalone.yml` | pushes to `main` and PRs that change `shevek standalone` or the Dockerfile | the releases' executable, with its PostgreSQL, on six Linux distributions: a job, a backup, a crash, a restart and a restore |
| `full.yml` | nightly, before a release publishes, and by hand before a milestone closes (`gh workflow run full.yml`) | every Go test with the race detector, MinIO and Azurite; `helm.yml`; `compose.yml` and `standalone.yml` on amd64 and arm64; the compatibility suites (`compat.yml`), a job each |
| `docs.yml` | pushes to `main` and PRs that change a Markdown file | their links and anchors, and that [docs/README.md](README.md) reaches every page |
| `site.yml` | pushes to `main` and PRs that change `site/` or `docs/` | the website: its build, links, accessibility and pictures; publishes it when it is turned on ([Website](#website)) |
| `release.yml` | each version tag; by hand, a rehearsal | `full.yml`, then the images, the chart and the binaries, signed, and the GitHub release ([Release](#release)) |
| `published.yml` | by hand, after `main` or a release publishes | what is published, without signing in to ghcr.io: the README's quick start, the guide's first job, a backup restored under another master key, and the chart in kind, with `-f from=<version>` to upgrade from an earlier one |
| `secfix.yml` | off | secubot: Claude triages what security scanners find, and proposes fixes ([Security scanning](security-scanning.md)) |
| `bench.yml` | by hand | the [benchmarks against AWX](benchmarks.md) |

## Website

`site/` holds the website: its pages, and this documentation, which it builds from `docs/`. It needs
Node 22.23 or later:

```sh
cd site
npm ci
npm run dev      # http://localhost:4321/shevek/
npm run build    # into dist/, then checks every link and anchor
npm run a11y     # accessibility and pictures, with the installed Chrome (or SITE_BROWSER)
```

To take the screenshots again, see `scripts/shots.mjs`. When the top of the home page changes, run
`npm run card`: it makes the picture that shared links show. The figures in `src/lib/bench.ts` are
those of [Benchmarks](benchmarks.md).

`site.yml` publishes to GitHub Pages when the repository's variable `PUBLISH_SITE` is `true`. The
variable `SITE_URL` sets the address the site is built for.

## Release

Only an administrator can push a version tag. `release.yml` runs `full.yml`, then publishes; `latest`
and the GitHub release come last, once everything is signed.

1. In `CHANGELOG.md`, write the version's section. For a final version, replace `unreleased` with the
   date. `version` in the chart's `Chart.yaml` must be the same, without `-rc.N`.
2. Rehearse on `main`: `gh workflow run release.yml -f version=0.1.0-rc.1`. It builds and publishes
   to a registry inside the runner, and signs nothing.
3. Tag the commit and push the tag: `git tag v0.1.0-rc.1 && git push origin v0.1.0-rc.1`.
4. Check what is published: `gh workflow run published.yml -f version=0.1.0-rc.1`, and
   [its signatures](verify.md).
5. After a final version, set the next one in `Chart.yaml` and start its section in `CHANGELOG.md`:
   the charts of `main` are pre-releases of that version.

If a job fails, run the failed jobs again from the same run. If the code must change, use a new
version: never move a published tag.

## The user guide

[docs/guide](guide/README.md) has one page per task. The UI's help is
built from the same files, and `ui/src/lib/help.ts` says which one each page of the UI opens. Three
checks keep it true:

- `ui/src/guide.test.ts` fails when the guide names, in bold, a label that the UI doesn't have.
- `ui/src/lib/help.test.ts` fails when a page of the UI has no help, or opens a page or a section that
  the guide doesn't have.
- `ui/scripts/guide-walk.mjs` follows the guide's steps in a browser and takes its pictures again. Run
  it when you change a page that the guide describes. The top of the file has the commands.
