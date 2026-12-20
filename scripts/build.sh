#!/bin/sh
# Copyright the gapdiff contributors.
# SPDX-License-Identifier: Apache-2.0

# Build gapdiff for one platform with the release settings.
#
#   scripts/build.sh <goos> <goarch> <dir>
#
# It writes <dir>/gapdiff, or <dir>/gapdiff.exe for windows, and fails if
# the binary links code from Go's net package. scripts/check.sh and
# scripts/release.sh both build through it.
set -eu

if [ $# -ne 3 ]; then
	echo "usage: scripts/build.sh <goos> <goarch> <dir>" >&2
	exit 2
fi
cd "$(dirname "$0")/.."

# Fix every setting that changes the binary, so that the same commit and Go
# version give the same bytes on any machine.
export GOOS="$1" GOARCH="$2" CGO_ENABLED=0 GOFLAGS='' GOWORK=off GOEXPERIMENT='' GOAMD64=v1 GOARM64=v8.0
binary=$3/gapdiff
[ "$GOOS" = windows ] && binary=$3/gapdiff.exe

# gapdiff never opens a network connection, so nothing may import package
# net. On windows, golang.org/x/sys/windows imports it for the result type
# of one method, and bubbletea and lipgloss import x/sys/windows. That
# links net's start-up code there, which initialises Winsock, and the check
# after the build allows exactly that.
if [ "$GOOS" != windows ] && go list -deps . | grep -qx net; then
	echo "gapdiff for $GOOS/$GOARCH imports package net through:" >&2
	go list -deps -f '{{.ImportPath}}: {{join .Imports " "}}' . | grep -E '(^| )net( |$)' >&2
	exit 1
fi
go build -trimpath -o "$binary" .

# No function of package net other than its start-up code may be linked.
if go tool nm "$binary" | awk '($2 == "T" || $2 == "t") && $3 ~ /^net\./ && $3 !~ /^net\.init(\.[0-9]+)?$/ { print; found = 1 } END { exit !found }' >&2; then
	echo "gapdiff for $GOOS/$GOARCH links the net functions above" >&2
	exit 1
fi
