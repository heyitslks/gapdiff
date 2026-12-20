#!/bin/sh
# Copyright the gapdiff contributors.
# SPDX-License-Identifier: Apache-2.0
# Fail if the tests cover less than 90% of the statements.
#
#   scripts/coverage.sh [profile]
#
# profile is a go test -coverprofile file. Without one, it runs the tests to
# write one. It prints the total either way.
set -eu

min=90
if [ $# -gt 1 ]; then
	echo "usage: scripts/coverage.sh [profile]" >&2
	exit 2
fi
profile=${1:-}
case $profile in
"" | /*) ;;
*) profile=$PWD/$profile ;;
esac
cd "$(dirname "$0")/.."

if [ -z "$profile" ]; then
	profile=$(mktemp)
	trap 'rm -f "$profile"' EXIT
	go test -count=1 -coverprofile="$profile" ./...
fi

total=$(go tool cover -func="$profile" | awk '$1 == "total:" { sub(/%$/, "", $NF); print $NF }')
if [ -z "$total" ]; then
	echo "no total in $profile" >&2
	exit 1
fi
echo "statement coverage: $total%, the minimum is $min%"
if ! awk -v total="$total" -v min="$min" 'BEGIN { exit !(total >= min) }'; then
	echo "statement coverage is below $min%" >&2
	exit 1
fi
