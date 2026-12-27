#!/bin/sh
# The PostgreSQL that `shevek standalone` starts, built from its official source with only what
# Shevek needs, and with the libraries it uses, so that it runs from any folder.
#   scripts/postgres-bundle.sh build DIR [CONFIGURE OPTION...]
#                 writes DIR/postgres.tar.xz, and the license texts to DIR/licenses/
#   scripts/postgres-bundle.sh outdated
#                 fails when a newer minor release is out: set its version and checksum here
# It runs on the glibc it is built with, or a newer one (the Dockerfile's postgres stage).
set -eu
major=16
version=16.16
sha256=9d5cd8633043b75740d5d59749c6b7365e6aeb53c47098b1a5e80bb18f87881a

build() {
	mkdir -p "$1/licenses/postgresql"
	out=$(cd "$1" && pwd)
	shift
	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
	curl -fsSL --retry 5 -o "$work/source.tar.bz2" "https://ftp.postgresql.org/pub/source/v$version/postgresql-$version.tar.bz2"
	echo "$sha256  $work/source.tar.bz2" | sha256sum -c - >&2
	mkdir "$work/source"
	tar -xjf "$work/source.tar.bz2" -C "$work/source" --strip-components=1
	cd "$work/source"
	# make turns $$ into $, and the quotes keep the shell off it: the linker gets $ORIGIN/../lib, the
	# lib folder beside bin, wherever that is. An RPATH also serves the libraries' own libraries.
	./configure --quiet --prefix=/pgsql --without-readline \
		LDFLAGS="-Wl,--disable-new-dtags -Wl,-rpath,'\$\$ORIGIN/../lib'" --disable-rpath "$@"
	make -s -j"${JOBS:-$(nproc)}" >"$work/make.log" 2>&1 || { tail -50 "$work/make.log" >&2; exit 1; }
	make -s install-strip DESTDIR="$work/root" >"$work/make.log" 2>&1 || { tail -50 "$work/make.log" >&2; exit 1; }

	from=$work/root/pgsql to=$work/bundle
	mkdir -p "$to/bin" "$to/lib"
	for program in postgres initdb pg_dump pg_restore; do cp "$from/bin/$program" "$to/bin/"; done
	cp -r "$from/share" "$to/share"
	cp "$from"/lib/*.so "$to/lib/"
	cp -L "$from/lib/libpq.so.5" "$to/lib/"
	rm -f "$to"/lib/libecpg* "$to"/lib/libpgtypes* "$to/lib/libpq.so"
	echo "$version" >"$to/VERSION"
	cp COPYRIGHT "$out/licenses/postgresql/"

	# The C and C++ libraries are the system's, as every distribution has them; the rest goes along.
	ldd "$to"/bin/* "$to"/lib/*.so* | awk '$2 == "=>" && $3 ~ /^\// { print $3 }' | sort -u |
		grep -vE "^$work/|/(libc|libm|libdl|librt|libpthread|libresolv|libstdc\+\+|libgcc_s)\.so" >"$work/libraries" || true
	while read -r library; do
		cp -L "$library" "$to/lib/"
		if command -v rpm >/dev/null; then
			package=$(rpm -qf --qf '%{NAME}' "$library")
			cp -r "/usr/share/licenses/$package" "$out/licenses/"
		fi
	done <"$work/libraries"

	tar --sort=name --owner=0 --group=0 --numeric-owner --mtime=@0 -C "$to" -cf - . | xz -T0 -8 >"$out/postgres.tar.xz"
	ls -l "$out/postgres.tar.xz" >&2
}

outdated() {
	latest=$(curl -fsS --retry 5 https://www.postgresql.org/versions.json |
		jq -r --arg major "$major" '.[] | select(.major == $major) | .major + "." + .latestMinor')
	if [ "$latest" != "$version" ]; then
		echo "PostgreSQL $latest is out, and shevek standalone has $version: update $0" >&2
		exit 1
	fi
	echo "PostgreSQL $version is the latest $major"
}

case "${1:-}" in
build)
	[ $# -ge 2 ] || { sed -n '2,9p' "$0" >&2; exit 2; }
	shift
	build "$@"
	;;
outdated) outdated ;;
*)
	sed -n '2,9p' "$0" >&2
	exit 2
	;;
esac
