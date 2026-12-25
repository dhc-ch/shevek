#!/bin/sh
# Checks that a version can be released, and prints its notes: its section of
# CHANGELOG.md. A candidate (0.1.0-rc.1) has those of its final version.
#   scripts/release-notes.sh VERSION
set -eu
version=$1
cd "$(dirname "$0")/.."
echo "$version" | grep -qE '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.(0|[1-9][0-9]*))?$' ||
	{ echo "$version is neither X.Y.Z nor X.Y.Z-rc.N" >&2; exit 1; }
final=${version%%-*}
chart=$(sed -n 's/^version: *//p' deploy/helm/shevek/Chart.yaml)
[ "$chart" = "$final" ] ||
	{ echo "Chart.yaml has version $chart, not $final" >&2; exit 1; }
heading=$(awk -v v="$final" '$1 == "##" && $2 == v' CHANGELOG.md)
[ -n "$heading" ] || { echo "CHANGELOG.md has no section \"## $final\"" >&2; exit 1; }
if [ "$version" = "$final" ] && ! echo "$heading" | grep -qE ' - [0-9]{4}-[0-9]{2}-[0-9]{2}$'; then
	echo "CHANGELOG.md: give $final its date: \"## $final - YYYY-MM-DD\"" >&2
	exit 1
fi
awk -v v="$final" '$1 == "##" { on = ($2 == v); next } on' CHANGELOG.md
