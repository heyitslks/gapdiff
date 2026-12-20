#!/bin/sh
# Copyright the gapdiff contributors.
# SPDX-License-Identifier: Apache-2.0

set -eu
cd "$(dirname "$0")/.."

echo "gofmt"
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "gofmt wants to change:"
	echo "$unformatted"
	exit 1
fi

echo "go vet"
go vet ./...

echo "go test"
go test ./...

echo "copyright and license lines"
scripts/headers.sh

echo "THIRD_PARTY_NOTICES is current"
go run ./scripts/notices -check

echo "build like a release, without package net"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
scripts/build.sh "$(go env GOOS)" "$(go env GOARCH)" "$out"

echo "ok"
