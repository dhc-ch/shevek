# Shevek

An AWX-compatible automation controller: a Go server with AWX's `/api/v2`, PostgreSQL, and a
React/Vite/TypeScript UI. AWX's clients (the `awx` CLI, the `awx.awx` collection, the Terraform
provider) must keep working against it.

## Layout

- `cmd/shevek`: the server and its commands. `cmd/shevekbench`, `cmd/gendocs` and
  `cmd/shevek-jobexec` are tools and helpers.
- `internal/`: the server's packages. Database migrations are in `internal/db/migrations`,
  numbered `NNNN_name.sql`, one more than the last.
- `test/`: Go integration tests against an in-process server and a real PostgreSQL.
  - `test/kind` runs against the Helm chart in kind (CI only).
  - `test/isolation` runs against the Compose image (CI only).
  - `test/standalone` runs the releases' binary, `shevek standalone`, on several distributions
    (`standalone.yml`); docs/development.md has the commands to run it locally.
  - `test/awximport` fills a real AWX 24.6.1 and compares what `import-awx` makes of it (CI only,
    `import-awx.yml`). What differs on purpose is in its `known-differences.yml`.
- `ui/`: the web UI. Its logic lives in `ui/src/lib/*.ts`, with a Vitest test next to each file.
- `site/`: the website (Astro and Starlight). It builds `docs/` into its own pages at each build
  (`site/scripts/docs.mjs`); `site.yml` publishes it only when the variable `PUBLISH_SITE` is `true`.
- `compat/`: AWX's own client test suites, run against a throwaway stack (`compat/run.py`).
- `deploy/`: Compose and the Helm chart. `docs/README.md` is the index of the docs: one page per
  subject. `make links` checks their links, and that the index reaches each page.

## Tests

Run the tests of what you changed, and nothing else: CI runs the rest on push.

- **Go code:** `make test` (vet and `go test -short ./...`, about 30 s), then the full tests
  of the area you changed: `go test ./test/ -run 'TestArea'`, without `-short`.
- **UI (`ui/`):** `cd ui && npx tsc --noEmit -p . && npx vitest run`, then check the page in
  the browser (below).
- **The Helm chart:** `helm lint deploy/helm/shevek`, and `helm template` with the values you
  changed. `helm.yml` installs it in kind on push.
- **The website (`site/`):** `cd site && npm run build && npm run a11y` (Node 22.23 or later).
- **Workflows, Compose, docs:** check that the file parses; there is nothing to run locally.
  A workflow is tested by its first run. A new setting or environment variable is Go code:
  `make test` checks `docs/configuration.md` and `config.Vars`.
- **Before a milestone closes:** `gh workflow run full.yml` and `make vuln` (needs Docker).
  full.yml also runs nightly: every Go test with the race detector, the chart and image tests,
  the import from a real AWX, and the compat suites; `make test-full` is the local Go part of it. `make vuln` scans the
  code, the UI's packages and both images.

Writing and running Go tests:

- **Slow tests:** mark a test that takes seconds with `slow(t)`. A test that runs jobs with
  ansible-runner calls `requireAnsible(t)`, which also counts as slow. Both keep the test out of
  the short suite. CI's short job has no ansible-runner, so an unmarked job test fails there.
- **PostgreSQL:** the tests use `SHEVEK_TEST_DATABASE_URL`, as CI does, or else start a
  throwaway PostgreSQL 16. The first run downloads its binaries from Maven Central
  (repo1.maven.org) into `~/.cache/shevek/embedded-postgres`; later runs need no network.
- **Running everything locally:** job tests need `ansible-runner` on the PATH; the object
  storage tests need `SHEVEK_TEST_S3_*` and `SHEVEK_TEST_AZURITE_BLOB_ENDPOINT` (see
  `test/archive_storage_test.go`). The AWS Secrets Manager lookup test needs moto, as
  `full.yml` starts it: `docker run -d -p 5000:5000 -e INITIAL_NO_AUTH_ACTION_COUNT=0
  motoserver/moto:5.2.5`, then `SHEVEK_TEST_MOTO_ENDPOINT=http://127.0.0.1:5000 go test
  ./test/ -run TestAWSSecretsManagerMoto`. The endpoint takes an IP address, not a host name:
  the test lists it in `CREDENTIAL_LOOKUP_ALLOWED_LOCAL_ADDRESSES`. It resets moto first, so
  it runs again on the same server.
- **Email through Mailpit:** `TestEmailMailpit` needs the three Mailpits of `full.yml`'s
  "Mailpit" step (run its lines by hand: they make the certificate in `/tmp/mailpit`), then
  `SHEVEK_TEST_MAILPIT_PLAIN=127.0.0.1:1025,http://127.0.0.1:8025`, `_STARTTLS` (ports
  1026, 8026), `_TLS` (1027, 8027) and `SHEVEK_TEST_MAILPIT_CA=/tmp/mailpit/cert.pem`. It
  empties each Mailpit first.

CI and the browser:

- **CI on push:**
  - `ci.yml` runs on every push that changes more than docs, `.gitignore` or `LICENSE`, and on
    every PR: the short suite and the UI. On `main` it then publishes both images and the
    chart's pre-release on ghcr.io.
  - `release.yml` runs on a version tag; by hand, it rehearses without publishing
    (docs/development.md, "Release"). Never tag without the owner's go.
  - `helm.yml` (the chart in kind) runs when the chart, the Dockerfile, the agent or the
    Ansible runner change;
    `compose.yml` (the image with Compose) when Compose, the Dockerfile or the job helper do.
- **Security scanning** (docs/security-scanning.md): nothing fails CI on a known
  vulnerability. `secfix.yml` runs secubot, which has Claude triage and fix what
  scanners find; it is off, as the repository has none of its secrets. Dependabot proposes the plain upgrades, and CodeQL analyzes each
  push.
- **Checking the UI in a browser:** use the compat stack at http://localhost:8053
  (`admin` / `compat`), started with the UI override:

  ```sh
  (cd ui && npm run build)
  docker compose -f compat/docker-compose.yml -f compat/docker-compose.ui.yml up -d --build --wait
  ```

  After a UI-only change, run `npm run build` and reload the page. Rebuild the stack only when
  Go code changed. Its database is recreated on each rebuild, so sign in again.

## Rules

- Run `gofmt -l .` on the whole tree before committing; CI fails on any unformatted file.
- `docs/configuration.md` and `ui/src/lib/settings.generated.json` are generated by
  `go run ./cmd/gendocs` from the settings definitions and `internal/config/vars.go`. When you
  add a setting or an environment variable, regenerate them. Add each new variable to
  `config.Vars`: a test checks that every variable the code reads is listed. Place each new
  setting in `ui/src/lib/settingsLayout.ts`: the layout's test fails until it is placed.
- A feature comes with tests, docs, and its row in `docs/parity.md`. When a compat target starts
  passing, remove it from `compat/known-failures.yml`.
- The roadmap is `docs/ROADMAP.md`, one page; GitHub has its milestones and issues. Keep the two in
  sync.
- A resource declares its security, and `TestResourcesDecideTheirSecurity` fails until it does:
  `Sensitive` on a field that can hold a secret, `ChildPerm` on an associable sublist, and
  `Owner` on a foreign key of a resource without a content type. The full tests also fail if a
  field that isn't `Sensitive` ends up holding a ciphertext.
- A stored secret opens only in its table, column and row. The engine handles that for `Sensitive`
  fields; SQL that reads one passes it to `crypto.Load`, and SQL that writes one to `crypto.Store`,
  with the row's id (`api.ReserveID` before an insert, `api.MoveSecrets` after a copy in SQL).
  Renaming such a table or column needs its secrets sealed again.
- New dependencies, Go or images, pin an exact version; the latest stable release is fine.
  For Python, use `uv`.

## Git

- Commit on `main`, with no Claude or co-author trailers.
- A ruleset on `main` requires a PR and green checks, which administrators bypass: pushes, the
  owner's and Claude Code's, go straight to it. Dependabot opens PRs. Another ruleset keeps
  version tags to administrators.
- Stage explicit paths, never `git add -A`. The dotfiles at the root (`.bashrc`, `.claude/`,
  `.idea`, `.mcp.json`, `.playwright-mcp/`...) are not part of the project; `.gitignore` lists
  them.
