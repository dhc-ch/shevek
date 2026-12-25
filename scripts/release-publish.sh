#!/bin/bash
# Publishes a release's images and chart: one image index per image, for amd64
# and arm64, from the OCI layouts that release.yml built, then the chart.
# Writes each digest to $GITHUB_OUTPUT. It needs crane, helm and jq.
#   scripts/release-publish.sh REGISTRY VERSION DIR
# DIR holds <arch>/<image>/, an OCI layout each. REGISTRY is ghcr.io/<owner>,
# or localhost:5000/<owner> for a rehearsal.
set -euo pipefail
registry=$1 version=$2 dir=$3
output=${GITHUB_OUTPUT:-/dev/stdout}
plain=()
case $registry in localhost:*) plain=(--plain-http) ;; esac

for image in shevek shevek-all-in-one; do
	parts=()
	for arch in amd64 arm64; do
		layout=$dir/$arch/$image
		part=$registry/$image@$(jq -er '.manifests | if length == 1 then .[0].digest else error("one manifest expected") end' "$layout/index.json")
		crane push "$layout" "$part" >/dev/null
		parts+=(--manifest "$part")
	done
	crane index append "${parts[@]}" --tag "$registry/$image:$version" >/dev/null
	platforms=$(crane manifest "$registry/$image:$version" |
		jq -r '[.manifests[].platform | "\(.os)/\(.architecture)"] | sort | join(" ")')
	# "unknown" are the SBOM and the provenance of each platform's image.
	[ "$platforms" = "linux/amd64 linux/arm64 unknown/unknown unknown/unknown" ] ||
		{ echo "$image has: $platforms" >&2; exit 1; }
	echo "$image=$(crane digest "$registry/$image:$version")" >>"$output"
done

chart=$(mktemp -d)
trap 'rm -rf "$chart"' EXIT
helm package deploy/helm/shevek --version "$version" --app-version "$version" --destination "$chart"
helm push "${plain[@]}" "$chart/shevek-$version.tgz" "oci://$registry/charts"
echo "chart=$(crane digest "$registry/charts/shevek:$version")" >>"$output"
