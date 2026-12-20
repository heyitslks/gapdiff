#!/bin/sh
# Copyright the gapdiff contributors.
# SPDX-License-Identifier: Apache-2.0

# Fuzz every fuzz target in the module, one after another.
# Usage: scripts/fuzz.sh [fuzztime], where fuzztime is a go test -fuzztime
# value and defaults to 30s. A failing input is written to the package's
# testdata/fuzz, where go test runs it from then on.
set -eu
cd "$(dirname "$0")/.."

time=${1:-30s}
found=0
for pkg in $(go list ./...); do
	list=$(go test -list '^Fuzz' "$pkg")
	for name in $(echo "$list" | sed -n 's/^\(Fuzz[A-Za-z0-9_]*\)$/\1/p'); do
		echo "fuzz $name in $pkg for $time"
		go test -run '^$' -fuzz "^$name\$" -fuzztime "$time" "$pkg"
		found=$((found + 1))
	done
done

if [ "$found" -eq 0 ]; then
	echo "no fuzz targets found"
	exit 1
fi
echo "ok, $found targets"
