# Verify a release

Each release is built and signed by
[release.yml](../.github/workflows/release.yml), on GitHub's runners. The signatures are
[Sigstore](https://www.sigstore.dev)'s: they name the workflow and the tag that made them, so there is
no public key to download. The images of `main` are not signed.

You need [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) 3. Set the version, and
the identity that must have signed it:

```sh
version=0.1.0
signer=(
  --certificate-identity "https://github.com/dhc-ch/shevek/.github/workflows/release.yml@refs/tags/v$version"
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
)
```

## The images and the chart

```sh
cosign verify "${signer[@]}" ghcr.io/dhc-ch/shevek:$version
cosign verify "${signer[@]}" ghcr.io/dhc-ch/shevek-all-in-one:$version
cosign verify "${signer[@]}" ghcr.io/dhc-ch/charts/shevek:$version
```

Each command prints the digest it checked, and fails when the signature is missing or isn't
Shevek's. To run exactly what you checked, install the image by that digest.

## The binaries

Download the archive for your machine, `checksums.txt` and `checksums.txt.sigstore.json` from the
[release](https://github.com/dhc-ch/shevek/releases). In the same directory:

```sh
cosign verify-blob "${signer[@]}" --bundle checksums.txt.sigstore.json checksums.txt
sha256sum --check --ignore-missing checksums.txt
```

## Where a release was built

The images, the chart and the archives also have a provenance attestation, which says from which
commit and by which workflow run they were built. With the [GitHub CLI](https://cli.github.com):

```sh
gh attestation verify oci://ghcr.io/dhc-ch/shevek:$version --repo dhc-ch/shevek
gh attestation verify shevek_${version}_linux_amd64.tar.gz --repo dhc-ch/shevek
```

## What an image contains

Each image holds its SBOM, in SPDX, for each platform:

```sh
docker buildx imagetools inspect ghcr.io/dhc-ch/shevek:$version \
  --format '{{ json (index .SBOM "linux/amd64").SPDX }}'
```
