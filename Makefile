.PHONY: build ui ui-dev test test-ui test-full vet fmt-check dev-db run images vuln vuln-go vuln-web vuln-images sbom pinned-actions old-name links licenses lint lint-ui

# Vulnerability scanners, each pinned (Trivy's image by digest).
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.9.0
TRIVY       := aquasec/trivy:0.76.1@sha256:790fd66d1697395d8693d1acaa1ea702406a20f109b6fc7bac8db623eca6c06c
# The images vuln-images and sbom build and scan: Shevek, then the all-in-one.
IMAGES      ?= shevek:scan shevek-all-in-one:scan
# Trivy, without telemetry: it reads the local images through Docker, keeps its
# database in a volume between runs, and skips the findings accepted in
# .trivyignore.
TRIVY_ENV    = -e TRIVY_DISABLE_TELEMETRY=true -e TRIVY_SKIP_VERSION_CHECK=true
TRIVY_RUN    = docker run --rm $(TRIVY_ENV) -v /var/run/docker.sock:/var/run/docker.sock \
	-v shevek-trivy-cache:/root/.cache/trivy -v $(CURDIR)/.trivyignore:/trivyignore:ro $(TRIVY)

build:
	go build -o bin/shevek ./cmd/shevek

# Build the web UI into ui/dist (embedded by the next `make build`).
ui:
	cd ui && npm ci && npm run build

# UI dev server with hot reload, proxying the API to SHEVEK_URL (default :8052).
ui-dev:
	cd ui && npm run dev

vet:
	go vet ./...

# Lists the Go files gofmt would change, and fails if there are any (ci.yml
# checks the same).
fmt-check:
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then \
		echo "Format these files with gofmt -w:"; echo "$$unformatted"; exit 1; \
	fi

# The short suite, for each change (about 30 s): slow tests (jobs run with
# ansible-runner and a few others) are left to test-full.
test: vet
	go test -short ./...

# The UI's typecheck and unit tests, after `npm ci` in ui/.
test-ui:
	cd ui && npx tsc --noEmit -p . && npx vitest run

# Everything, with the race detector (what full.yml runs nightly and before a
# milestone closes). With -race, ./test/ alone takes 7 to 10 minutes, past go
# test's default -timeout of 10m.
test-full: vet
	go test -race -timeout 30m ./...

dev-db:
	./scripts/dev-db.sh

run: build
	SHEVEK_DEV=1 ./bin/shevek serve

# Known vulnerabilities, by hand (docs/security-scanning.md).
# In CI, secubot scans (secfix.yml), but it builds only the all-in-one image:
# vuln-images is the only scan of the Shevek image.
vuln: vuln-go vuln-web vuln-images vuln-postgres

# The PostgreSQL inside `shevek standalone` is the latest minor release.
vuln-postgres:
	scripts/postgres-bundle.sh outdated

# What the Go code reaches, with the Go that builds the releases, go.mod's
# toolchain: govulncheck checks the standard library of the Go that runs it,
# which may be another one on this machine.
vuln-go:
	GOTOOLCHAIN=$$(awk '$$1 == "toolchain" { print $$2 }' go.mod) go run $(GOVULNCHECK) ./...

# The UI's npm dependencies, its build and test tools included.
vuln-web:
	cd ui && npm audit

# The Dockerfile's two images: Shevek (the default target), then the all-in-one.
images:
	docker build -t $(word 1,$(IMAGES)) .
	docker build --target all-in-one -t $(word 2,$(IMAGES)) .

# Both images: no HIGH or CRITICAL vulnerability that has a fix. Each image is
# scanned, then the target fails if either has one.
vuln-images: images
	rc=0; for i in $(IMAGES); do \
		$(TRIVY_RUN) image --quiet --scanners vuln --ignorefile /trivyignore \
			--severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 $$i || rc=1; \
	done; exit $$rc

# CycloneDX SBOMs in ./sbom: each image (its OS, Python and Go packages), and
# the UI's npm dependencies, which its image holds only as built files.
sbom: images
	mkdir -p sbom
	for i in $(IMAGES); do \
		$(TRIVY_RUN) image --quiet --format cyclonedx $$i \
			> sbom/$$(echo $$i | sed 's|.*/||; s|:.*||').cdx.json || exit 1; \
	done
	docker run --rm $(TRIVY_ENV) -v $(CURDIR)/ui/package.json:/ui/package.json:ro \
		-v $(CURDIR)/ui/package-lock.json:/ui/package-lock.json:ro \
		$(TRIVY) fs --quiet --format cyclonedx /ui > sbom/shevek-ui-npm.cdx.json

# Every action the workflows use is pinned to a commit, with its version in a
# comment (`uses: actions/checkout@<commit> # v4.4.0`), since whoever controls
# an action can move its tags; Dependabot keeps the pins current. Local
# workflows (./.github/workflows/...) are part of this repository. ci.yml runs
# this check.
pinned-actions:
	@unpinned=$$(grep -rnE '^[[:space:]]*(-[[:space:]]+)?uses:' .github/workflows \
		| grep -vE 'uses:[[:space:]]+(\./|[^@[:space:]]+@[0-9a-f]{40}([[:space:]]|$$))'); \
	if [ -n "$$unpinned" ]; then \
		echo "Pin these actions to a commit, with the version in a comment:"; \
		echo "$$unpinned"; exit 1; \
	fi

# The Go linters (.golangci.yml). Everything they find fails, except an error
# left unchecked before LINT_BASE: those can only go down. It needs the
# repository's history.
GOLANGCI_LINT := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
LINT_BASE     := a73ad8c
lint:
	go run $(GOLANGCI_LINT) run --disable errcheck ./...
	go run $(GOLANGCI_LINT) run --enable-only errcheck --new-from-rev=$(LINT_BASE) ./...

# ESLint on the UI, after `npm ci` in ui/.
lint-ui:
	cd ui && npm run lint

# Fails on a Go module whose license is not in the allowed list. `npm run build`
# checks the UI's packages (ui/scripts/licenses.mjs).
licenses:
	@sh scripts/go-licenses.sh check

# Links and anchors of the Markdown files, and docs/README.md's reach.
links:
	@python3 scripts/check-links.py

# The project's first name only where .old-name-allowed says it belongs.
old-name:
	@found=$$( { git grep -niI awxnext; git ls-files | grep -i awxnext; } \
		| grep -vE "$$(grep -vE '^(#|$$)' .old-name-allowed | paste -sd'|')"); \
	if [ -n "$$found" ]; then \
		echo "awxnext is now Shevek (docs/naming.md). Rename, or say why not in .old-name-allowed:"; \
		echo "$$found"; exit 1; \
	fi
