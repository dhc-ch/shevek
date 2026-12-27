# Security scanning

Three things look for vulnerabilities in Shevek, and a fourth, secubot, is off. None merges anything: the maintainer
reviews and merges every PR. A contributor needs none of them; `make vuln` runs without any
account.

- **secubot** ([secfix.yml](../.github/workflows/secfix.yml)) scans the code, its dependencies
  and the all-in-one image, has Claude triage each finding, and proposes fixes as draft PRs.
- **Dependabot** raises alerts and proposes upgrades of the dependencies.
- **CodeQL** analyzes the code and the workflows on each push.
- **`make vuln`** runs scanners by hand, on both images.

No scan fails CI: a vulnerability becomes an alert, an issue or a PR.

## secubot

**secubot is off here:** the repository has none of its secrets, so a run of `secfix.yml` fails. To
turn it on, add `ANTHROPIC_API_KEY`, and `SECUBOT_APP_ID` and `SECUBOT_APP_PRIVATE_KEY` of a GitHub
App installed on the repository, then run it by hand.

[secubot](https://github.com/damhau/secubot) is a reusable workflow of the maintainer's, optional here. Shevek calls it
from [secfix.yml](../.github/workflows/secfix.yml), pinned to a release's commit, and
configures it in [.secfix.yml](../.secfix.yml) ([its reference](https://github.com/damhau/secubot/blob/main/docs/configuration.md)).
A run has five steps:

1. **Scan**, with pinned scanners:
   - Trivy on the files: the Go modules, the UI's npm packages, the Helm chart and Compose
     files, secrets and licences;
   - Trivy on the image the Dockerfile builds by default;
   - govulncheck, which reports only what the code reaches;
   - gosec and Semgrep on the code.

   Each scanner's results go to Security, Code scanning, under `secubot/<tool>`. Trivy skips
   the IDs listed in [.trivyignore](../.trivyignore).
2. **Select.** secubot drops some findings:
   - those below high severity (`policy.min_severity`);
   - those under `paths.skip`: tests and their data, the docs, the compatibility harness and
     the built UI;
   - those suppressed or already handled (a `secfix/<id>` branch, a PR or an issue);
   - dependency upgrades with a minor or patch fix, which are left to Dependabot.

   It ranks the rest and keeps the first `policy.max_triage` (10). At most `policy.max_prs`
   (3) become fixes in a run; the others wait for the next one.
3. **Triage.** Claude reads the code, without running anything, in one session: an analysis.
   secubot can add a second session, a review that tries to refute it, but `.secfix.yml` turns
   it off (`policy.challenge: false`) to halve the cost. What happens next depends on the
   verdict:
   - a false positive is suppressed for 30 days if Claude is highly confident and the finding
     is not critical; otherwise it becomes an issue, for a human to confirm;
   - a real finding goes to a fix;
   - a doubtful one, a hard-coded secret or a suspected prompt injection becomes an issue.
4. **Fix.** Claude edits the code. Besides reading and editing, it may run only `.secfix.yml`'s
   `build` and `test` commands, the rescan, and `go get` and `go mod tidy` for a Go module.
   secubot then runs `build` (`make fmt-check build`) and `test` (`make test test-ui`) itself,
   and scans again. It allows up to 3 attempts.

   A fix never touches `.github/`, `.trivyignore`, `SECURITY.md` or `CLAUDE.md`, and changes
   authentication or cryptography code only when the finding is there.
5. **Publish.** A step with no model checks each patch again, then opens it as a **draft** PR
   labelled `security` on a `secfix/<id>` branch, or opens a `[secfix:<id>]` issue.

The run's summary lists each finding handled, its verdict and what became of it, with the
reasoning. It also lists the findings left alone, and why. Claude runs on the
`ANTHROPIC_API_KEY` secret, within `.secfix.yml`'s budgets: $1.50 per triage (one session for
each finding) and $5 per fix.

**Once it is on, it runs by hand, and publishes:** `gh workflow run secfix.yml`,
or Actions, secfix, Run workflow. Each fix's patch is also kept in the run's
`secubot-fix-<id>` artifacts. To try it without publishing, put `dry-run: true` back under
`with:` in `secfix.yml`: a dry run scans, triages and fixes, but opens nothing. A daily
schedule is written in `secfix.yml`, commented out: uncomment it to run secubot daily.
harden-runner only records the jobs' outbound connections (`egress-policy: audit`). `block`
alone would break the run: secubot's lists lack repo1.maven.org (the tests' PostgreSQL) and
Docker Hub (the image's base images). Since v1.2.0, `extra-allowed-endpoints` under `with:`
can add them; Shevek has not done this.

How to handle what it publishes:

- **A PR.** secubot opens PRs as the owner's secubot GitHub App, whose ID and key are the
  `SECUBOT_APP_ID` and `SECUBOT_APP_PRIVATE_KEY` secrets, so CI runs on them as on any PR.
  Without those secrets it falls back to the workflow's `GITHUB_TOKEN`: GitHub starts no
  workflow on that token's events, so close and reopen such a PR to run CI, and Actions must
  be allowed to create PRs (Settings, Actions, General). Then merge the PR, or close it:
  secubot then leaves the finding alone for 90 days.
- **An issue.** Close an issue as **Not planned**, with a comment saying why, to dismiss the
  finding for 180 days.
- **A finding that goes away** (a merged Dependabot PR, a fix by hand): the next run closes
  its secubot issue or PR, except the issues of hard-coded secrets.
- **Noise.** Add a pattern to `paths.skip`, or an entry to `suppressions`, with its reason and
  an expiry date. Both are reviewed like code. The suppressions triage decides are kept on
  the `secfix-state` branch.

secubot builds and scans the stage `.secfix.yml` names (`scanners.trivy_image.target`):
`all-in-one`, which contains everything the `shevek` image does except its Debian base image.
`make vuln-images` scans both.

To turn secubot off, delete `secfix.yml`. The `secfix/*` branches and `secfix-state` can be
deleted at any time.

## Scanning by hand

The [Makefile](../Makefile) pins its own scanners:

- **Go code** (`make vuln-go`): govulncheck, which reports only the vulnerabilities the code
  reaches, in its modules and in the standard library of the Go that builds it (the
  `toolchain` line of `go.mod`).
- **UI dependencies** (`make vuln-web`): `npm audit` in `ui/`, build and test tools included.
- **Images** (`make vuln-images`): both images built, then scanned with Trivy: Debian packages,
  the all-in-one image's Python packages (ansible-core, ansible-runner and theirs), and the Go
  modules and standard library of the binaries. Any HIGH or CRITICAL vulnerability that has a
  fix fails the scan.
- **SBOMs** (`make sbom`): CycloneDX SBOMs in `sbom/`, one for each image and one for the UI's
  npm dependencies. The images hold the UI as built files, which neither the image scan nor
  the image SBOMs see; the UI's SBOM lists the packages built into it (its `dependencies`,
  not the build and test tools).
- **The PostgreSQL inside `shevek standalone`** (`make vuln-postgres`): fails when a newer minor
  release is out. No scanner sees it: update the version and checksum in
  `scripts/postgres-bundle.sh`, and release.

`make vuln` runs the four (the images need Docker; Trivy keeps its database in the
`shevek-trivy-cache` volume). Until 2026-11-01, a `security.yml` workflow ran them in CI;
secubot replaced it (M9-04). When one fails:

- **Upgrade** what has the fix: the Go module (`go get`), the npm package, Go itself (the
  `toolchain` line of `go.mod`; the Dockerfile's `golang:1.26` takes the latest patch release),
  or a base image. The images upgrade their Debian packages as they build, so Debian's
  fixes reach the next build.
- **Accept** an image finding that cannot be fixed or does not apply by adding its ID to
  [.trivyignore](../.trivyignore), with the reason and an expiry date (`CVE-2026-12345
  exp:2027-01-31`), after which it fails the scan again. secubot's Trivy reads the same file.

## Dependabot

Dependabot watches the Go modules, the UI's npm packages, the workflows' actions and the
Dockerfile's base images ([dependabot.yml](../.github/dependabot.yml)):

- **Alerts** (Security, Dependabot) when a vulnerability is published in a Go module, an npm
  package or an action Shevek uses. Base images are not covered: secubot's Trivy scans the
  all-in-one image, and `make vuln-images` both.
- **Security updates:** a PR for each alert that has a fix, opened as soon as the alert is
  raised.
- **Version updates,** weekly: the minor and patch releases of each ecosystem in one PR, each
  new major version in a PR of its own. A release is proposed once it is 7 days old, as
  malicious releases are usually found and pulled sooner.
- **No major versions for the UI** (vite 8, react-router 8, TypeScript 7,
  `@vitejs/plugin-react` 6...): a UI major upgrade becomes a roadmap task when the owner
  chooses, with the UI checked in the browser, not a Dependabot PR. vitest 5 also needs Node
  22.12 to run the tests locally. The `node` base image's major is left out too: Node 22 builds
  the UI, in the Dockerfile and in the workflows' `node-version`, and they move together, by
  hand. Dependabot's alerts still report the UI's vulnerabilities. When the only fix is a
  major version, secubot may propose it as a draft PR, and the owner decides.

CI runs on each PR, whatever it changes, and the owner reviews and merges them. A ruleset on
`main` requires a PR whose checks pass, and refuses force pushes and deletion; the repository's
administrators bypass it, so the owner's pushes go straight to `main`. The PRs carry the
`dependencies` label.

The Dockerfile's base images keep floating tags (`golang:1.26`, `node:22`,
`python:3.14-slim-bookworm`, `debian:bookworm-slim`), not digests. Each build
takes their latest patch release, so a fix in Go's standard library, which is compiled into the
binaries, or in Debian reaches the next image without waiting for a PR. Digests would make
builds reproducible, but the images already upgrade their Debian packages and
install the latest PostgreSQL client as they build, so they would not be reproducible anyway.
secubot's image scan catches a tag that brings a vulnerability into the all-in-one image, and
`make vuln-images` into either image. Dependabot proposes the next
lines (Go 1.27, Python 3.13...); uv is pinned to a release (`ghcr.io/astral-sh/uv:0.13.5`).
For Python, it proposes only the lines that the image's ansible-core runs on (3.12 to 3.14 for
ansible-core 2.20). When ansible-core moves, move that bound in `dependabot.yml` too.

## CodeQL

CodeQL's default setup (a repository setting, with no workflow file) analyzes the Go code, the
UI's TypeScript, the Python scripts and the workflows on each push to main, on each PR and
weekly. Its findings are under Security, Code scanning. Each one is fixed, filed as an issue
(labelled `security` when it gives access or rights a user should not have, `bug`
otherwise), or dismissed with the reason: a false positive, or behaviour that is meant, such
as a notification's `disable_ssl_verification`. An alert that an issue tracks stays open until
the fix closes it.

## Pinned actions

Every action in the workflows is pinned to a commit, with its version in a comment:
`uses: actions/checkout@<commit> # v4.4.0`. Whoever controls an action can move its tags to
other code, but a commit always names the same code. Dependabot's PRs move the commit and the
comment together. To add an action,
look up the commit of its release, `gh api repos/<owner>/<action>/commits/<version> --jq
.sha`, or pin it with [pinact](https://github.com/suzuki-shunsuke/pinact). CI fails on an
action used by tag (`make pinned-actions`).

## Reporting a vulnerability

Report a vulnerability in Shevek privately, through **Report a vulnerability** on the
repository's Security tab, not in an issue. [SECURITY.md](../SECURITY.md) says what is
supported (the latest image from `main`) and what to include, and promises an acknowledgement
within 7 days. The report becomes a draft security advisory, where the fix is discussed and
from which it is published.
