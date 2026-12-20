#!/bin/sh
# Copyright the gapdiff contributors.
# SPDX-License-Identifier: Apache-2.0

# Verify a downloaded gapdiff release: the checksums, the build provenance of
# every file, the SBOM attestation of every archive, and the cosign signature
# of SHA256SUMS. The release workflow runs it before it publishes a release,
# and the README shows the same commands one by one.
#
#   scripts/verify-release.sh <version> <dir> [trusted_root.jsonl]
#
# <dir> holds the release assets. Without a trusted root, gh fetches the
# attestations from GitHub, and gh and cosign fetch the current Sigstore
# keys. With the file that `gh attestation trusted-root` writes on a machine
# with network, nothing is fetched: every check runs from the bundles in
# <dir> and that file.
#
# It needs gh and cosign, and sha256sum or shasum.
set -eu

if [ $# -lt 2 ] || [ $# -gt 3 ]; then
	echo "usage: scripts/verify-release.sh <version> <dir> [trusted_root.jsonl]" >&2
	exit 2
fi
version=${1#v}
root=
if [ $# -eq 3 ]; then
	root=$(cd "$(dirname "$3")" && pwd)/$(basename "$3")
fi
cd "$2"

repo=heyitslks/gapdiff
# The repository's numeric ID. A bundle names the repository its signer ran
# in, and the ID tells this repository from any later one with its name.
repo_id=1502344089
workflow=$repo/.github/workflows/build.yml
identity=https://github.com/$workflow@refs/heads/main
issuer=https://token.actions.githubusercontent.com
provenance=gapdiff_${version}_provenance.sigstore.json
sbom=gapdiff_${version}_sbom.spdx.json
sbom_bundle=gapdiff_${version}_sbom.sigstore.json

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# attestation <file> <bundle> [flag ...] checks one attestation of file. It
# must come from build.yml in this repository, run for a push to main on a
# GitHub-hosted runner.
attestation() {
	file=$1 bundle=$2
	shift 2
	if [ -n "$root" ]; then
		set -- "$@" --bundle "$bundle" --custom-trusted-root "$root"
	fi
	if ! gh attestation verify "$file" --repo "$repo" --signer-workflow "$workflow" \
		--source-ref refs/heads/main --deny-self-hosted-runners "$@" \
		--format json --jq '.[].verificationResult.signature.certificate.sourceRepositoryIdentifier' \
		>"$tmp/ids" 2>"$tmp/err"; then
		cat "$tmp/err" >&2
		echo "FAIL  $file" >&2
		exit 1
	fi
	if [ ! -s "$tmp/ids" ] || grep -qvx "$repo_id" "$tmp/ids"; then
		echo "FAIL  $file: attested in repository ID $(sort -u "$tmp/ids" | tr '\n' ' '), not $repo_id" >&2
		exit 1
	fi
}

archives=$(awk '{ print $2 }' SHA256SUMS)
if [ "$(echo "$archives" | grep -c "^gapdiff_${version}_")" -ne 6 ]; then
	echo "FAIL  SHA256SUMS does not list six gapdiff $version archives" >&2
	exit 1
fi

sha256=sha256sum
command -v sha256sum >/dev/null 2>&1 || sha256="shasum -a 256"
if ! $sha256 -c SHA256SUMS >"$tmp/out" 2>&1; then
	grep -v ': OK$' "$tmp/out" >&2
	echo "FAIL  SHA256SUMS does not match the archives" >&2
	exit 1
fi
echo "ok    SHA256SUMS matches the six archives"

for file in $archives SHA256SUMS "$sbom"; do
	attestation "$file" "$provenance"
	echo "ok    build provenance of $file"
done

for file in $archives; do
	attestation "$file" "$sbom_bundle" --predicate-type https://spdx.dev/Document/v2.3
	echo "ok    SBOM attestation of $file"
done

if [ -n "$root" ]; then
	# cosign takes one trusted root, not gh's list. The Sigstore public good
	# instance, which signs for public repositories, is the line with its
	# certificate authority.
	grep -F '"https://fulcio.sigstore.dev"' "$root" >"$tmp/sigstore.json" || true
	if [ "$(grep -c . "$tmp/sigstore.json")" -ne 1 ]; then
		echo "FAIL  $root does not hold exactly one Sigstore public good root" >&2
		exit 1
	fi
	set -- --trusted-root "$tmp/sigstore.json"
else
	set --
fi
if ! cosign verify-blob SHA256SUMS --bundle SHA256SUMS.sigstore.json \
	--certificate-identity "$identity" --certificate-oidc-issuer "$issuer" "$@" >"$tmp/out" 2>&1; then
	cat "$tmp/out" >&2
	echo "FAIL  cosign signature of SHA256SUMS" >&2
	exit 1
fi
echo "ok    cosign signature of SHA256SUMS"
