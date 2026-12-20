#!/bin/sh
# Copyright the gapdiff contributors.
# SPDX-License-Identifier: Apache-2.0

# Build gapdiff's release archives and their SHA256SUMS.
#
#   scripts/release.sh <version> <out-dir>
#
# Run it in a clean checkout of the tag v<version>, the way CI does. Go
# stamps the version from that tag, so the binaries print it. The same
# commit gives byte-identical archives on any machine, so anyone can rebuild
# a release and compare SHA256SUMS. <out-dir> must be empty or not exist.
set -eu

if [ $# -ne 2 ]; then
	echo "usage: scripts/release.sh <version> <out-dir>" >&2
	exit 2
fi
version=${1#v}
out=$2
case $out in
/*) ;;
*) out=$PWD/$out ;;
esac
cd "$(dirname "$0")/.."

if [ -d "$out" ] && [ -n "$(ls -A "$out")" ]; then
	echo "release: $out is not empty" >&2
	exit 1
fi

# Build with exactly the toolchain that go.mod names, downloading it if the
# go on PATH is another version.
GOTOOLCHAIN=go$(sed -n 's/^go //p' go.mod)
export GOTOOLCHAIN

mkdir -p "$out"
bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT
for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
	goos=${target%/*}
	goarch=${target#*/}
	scripts/build.sh "$goos" "$goarch" "$bin/${goos}_$goarch"
done

# archive checks that every binary carries v$version from a clean checkout
# before it writes anything.
go run ./scripts/archive "$version" "$bin" "$out"
