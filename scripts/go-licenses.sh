#!/bin/sh
# The licenses of the Go modules in the binaries of the images.
#   scripts/go-licenses.sh check       fails on a license that is not allowed
#   scripts/go-licenses.sh save DIR    writes their texts and notices to DIR
#   scripts/go-licenses.sh tool        only compiles the tool, for the Dockerfile's cache
set -eu
allowed=Apache-2.0,BSD-2-Clause,BSD-3-Clause,ISC,MIT
tool=github.com/google/go-licenses/v2@v2.0.1
run() {
	what=$1
	shift
	log=$(mktemp)
	if ! go run "$tool" "$what" ./cmd/shevek ./cmd/shevek-jobexec --ignore github.com/dhc-ch/shevek "$@" 2>"$log"; then
		cat "$log" >&2
		exit 1
	fi
	rm -f "$log"
}
case "${1:-}" in
check)
	run check --allowed_licenses="$allowed"
	echo "every Go module's license is one of $allowed"
	;;
save)
	run save --save_path="$2" --force
	cp "$(go env GOROOT)/LICENSE" "$2/go-standard-library-LICENSE"
	;;
tool)
	go run "$tool" --help >/dev/null 2>&1
	;;
*)
	sed -n '2,5p' "$0" >&2
	exit 2
	;;
esac
