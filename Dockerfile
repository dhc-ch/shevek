# The base images keep floating tags, not digests: each build takes their
# latest patch release, so a fix in Go's standard library (compiled into the
# binaries) or in Debian reaches the next image without waiting for a PR.
# Dependabot proposes the next lines (docs/security-scanning.md).
FROM node:22 AS ui
WORKDIR /ui
COPY ui/package.json ui/package-lock.json ./
RUN npm ci
COPY ui/ ./
# The UI's help is built from the user guide.
COPY docs/guide /docs/guide
RUN npm run build

FROM golang:1.26 AS modules
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

FROM modules AS imports
COPY . .
RUN go list -e -deps -f '{{with .Module}}{{if not .Main}}{{$.ImportPath}}{{end}}{{end}}' \
	./cmd/shevek ./cmd/shevek-jobexec | sort -u > /imports

# The libraries are most of the compile, and few commits change them: their
# layer comes before the source, and stays cached while the list of them does.
FROM modules AS build
COPY --from=imports /imports /imports
COPY scripts/go-licenses.sh scripts/
RUN CGO_ENABLED=0 go build -trimpath $(cat /imports) && scripts/go-licenses.sh tool
COPY . .
COPY --from=ui /ui/dist ./ui/dist
# Shevek's version and build, shown in the UI's About dialog (release.yml
# sets them; .git is not copied, so there is no VCS stamp to fall back on).
ARG VERSION=dev
ARG COMMIT=
ARG BUILT=
RUN pkg=github.com/dhc-ch/shevek/internal/version \
	&& flags="-s -w -X $pkg.Version=$VERSION -X $pkg.Commit=$COMMIT -X $pkg.Built=$BUILT" \
	&& CGO_ENABLED=0 go build -trimpath -ldflags="$flags" -o /out/shevek ./cmd/shevek \
	&& CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/shevek-jobexec ./cmd/shevek-jobexec
# The license texts of what the binaries hold: Go modules, and the UI's packages.
RUN scripts/go-licenses.sh save /out/doc/go \
	&& cp LICENSE NOTICE /out/doc/ && cp ui/dist/third-party-licenses.txt /out/doc/ui.txt

# The PostgreSQL of `shevek standalone`. It runs on the glibc of this image, 2.28,
# or a newer one: Debian 10, Ubuntu 20.04, RHEL 8 and what came after.
FROM almalinux:10 AS postgres-build
RUN dnf install -y --setopt=install_weak_deps=False gcc make perl bzip2 xz diffutils findutils zlib-devel libicu-devel
COPY scripts/postgres-bundle.sh /
RUN /postgres-bundle.sh build /out

FROM scratch AS postgres
COPY --from=postgres-build /out /

FROM build AS standalone
COPY --from=postgres /postgres.tar.xz internal/standalone/
RUN pkg=github.com/dhc-ch/shevek/internal/version \
	&& flags="-s -w -X $pkg.Version=$VERSION -X $pkg.Commit=$COMMIT -X $pkg.Built=$BUILT" \
	&& CGO_ENABLED=0 go build -trimpath -tags standalone -ldflags="$flags" -o /out/shevek ./cmd/shevek

# What release.yml puts in a release's archives: unlike the images' binary, this
# one holds PostgreSQL.
FROM scratch AS binaries
COPY --from=standalone /out/shevek /shevek
COPY --from=build /out/doc /licenses
COPY --from=postgres /licenses /licenses

FROM ghcr.io/astral-sh/uv:0.14.0 AS uv

# All-in-one: the control plane runs jobs itself with ansible-runner (no
# execution environment containers). Used by deploy/compose; good for small
# installs and for trying Shevek out.
FROM python:3.14-slim-bookworm AS all-in-one
# Debian's security fixes as soon as they are published, not when the base
# image is next rebuilt (make vuln-images scans the image). PostgreSQL 16's
# client tools (pg_dump, pg_restore) for shevek backup and restore, from the
# PostgreSQL project's repository: Debian's are version 15. The key's download
# retries: a dropped HTTP/2 stream failed full.yml's chart test
# (https://github.com/damhau/awxnext/actions/runs/43817781351).
# gpg stays when gnupg goes: ansible-galaxy verifies collection signatures with
# it in project syncs.
RUN apt-get update \
	&& apt-get upgrade -y \
	&& apt-get install -y --no-install-recommends git openssh-client sshpass ca-certificates curl gnupg libcap2-bin \
	&& curl -fsSL --retry 5 --retry-all-errors https://www.postgresql.org/media/keys/ACCC4CF8.asc | gpg --dearmor -o /usr/share/keyrings/pgdg.gpg \
	&& echo "deb [signed-by=/usr/share/keyrings/pgdg.gpg] http://apt.postgresql.org/pub/repos/apt bookworm-pgdg main" > /etc/apt/sources.list.d/pgdg.list \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends postgresql-client-16 gpg \
	&& apt-get purge -y curl gnupg && apt-get autoremove -y \
	&& rm -rf /var/lib/apt/lists/*
# With cryptography 51, ansible-core prints a deprecation warning in each job
# (up to 2.22.1). internal/standalone/ansible.go has the same versions.
RUN --mount=from=uv,source=/uv,target=/usr/local/bin/uv \
	uv pip install --system --no-cache ansible-core==2.20.10 ansible-runner==2.4.3 'cryptography<51'
# /runner as in AWX's execution environments, so the image runs container
# group jobs too.
RUN useradd --uid 1000 --home-dir /var/lib/shevek --create-home shevek \
	&& mkdir -p /var/lib/shevek/projects /var/lib/shevek/jobs /runner \
	&& chown -R shevek /var/lib/shevek /runner \
	&& chmod 0711 /var/lib/shevek && chmod 0700 /var/lib/shevek/projects
# Each job runs as a job user of its own (internal/jobexec): shevekjob0 to
# shevekjob127, uids 50000 to 50127 (under 65536 for user namespace remapping),
# homes emptied before and after each job, and the helper that switches to
# them, run by the server's group only, with the file capabilities it needs
# and no others.
RUN for i in $(seq 0 127); do \
		echo "shevekjob$i:x:$((50000 + i)):$((50000 + i))::/var/lib/shevek/jobs/home/shevekjob$i:/usr/sbin/nologin" >> /etc/passwd; \
		echo "shevekjob$i:x:$((50000 + i)):" >> /etc/group; \
	done
COPY --from=build /out/shevek-jobexec /usr/local/libexec/shevek-jobexec
RUN chown root:shevek /usr/local/libexec/shevek-jobexec \
	&& chmod 0750 /usr/local/libexec/shevek-jobexec \
	&& setcap cap_setuid,cap_setgid,cap_chown,cap_kill=ep /usr/local/libexec/shevek-jobexec
COPY --from=build /out/shevek /usr/local/bin/shevek
COPY --from=build /out/doc /usr/share/doc/shevek
COPY deploy/docker-entrypoint.sh /usr/local/bin/shevek-entrypoint
COPY scripts/seed-demo.py /usr/local/bin/seed-demo
RUN chmod 755 /usr/local/bin/shevek-entrypoint /usr/local/bin/seed-demo
ENV SHEVEK_CONTAINER_RUNTIME=none \
	SHEVEK_DEMO_REPO=/var/lib/shevek/demo-repo \
	HOME=/var/lib/shevek
USER shevek
WORKDIR /var/lib/shevek
VOLUME /var/lib/shevek
EXPOSE 8052
ENTRYPOINT ["shevek-entrypoint"]
CMD ["serve"]

# Default image, for Kubernetes (deploy/helm/shevek): the server with git and
# ssh for project syncs, and PostgreSQL 16's client tools for backups. Jobs run
# in pods or on remote agents: no Python, no Ansible.
FROM debian:bookworm-slim
RUN apt-get update \
	&& apt-get upgrade -y \
	&& apt-get install -y --no-install-recommends git openssh-client ca-certificates curl \
	&& curl -fsSL --retry 5 --retry-all-errors https://www.postgresql.org/media/keys/ACCC4CF8.asc -o /usr/share/keyrings/pgdg.asc \
	&& echo "deb [signed-by=/usr/share/keyrings/pgdg.asc] http://apt.postgresql.org/pub/repos/apt bookworm-pgdg main" > /etc/apt/sources.list.d/pgdg.list \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends postgresql-client-16 \
	&& apt-get purge -y curl && apt-get autoremove -y \
	&& rm -rf /var/lib/apt/lists/*
RUN useradd --uid 1000 --home-dir /var/lib/shevek --create-home shevek \
	&& mkdir -p /var/lib/shevek/projects /var/lib/shevek/jobs \
	&& chown -R shevek /var/lib/shevek \
	&& chmod 0711 /var/lib/shevek && chmod 0700 /var/lib/shevek/projects
COPY --from=build /out/shevek /usr/local/bin/shevek
COPY --from=build /out/doc /usr/share/doc/shevek
COPY --chmod=755 deploy/docker-entrypoint.sh /usr/local/bin/shevek-entrypoint
ENV HOME=/var/lib/shevek
USER shevek
WORKDIR /var/lib/shevek
VOLUME /var/lib/shevek
EXPOSE 8052
ENTRYPOINT ["shevek-entrypoint"]
CMD ["serve"]
