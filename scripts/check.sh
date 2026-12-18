#!/bin/sh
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

echo "build with CGO_ENABLED=0"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
CGO_ENABLED=0 go build -o "$out/gapdiff" .

echo "no net package"
if go list -deps . | grep -qx net; then
	echo "gapdiff depends on package net through:"
	go list -deps -f '{{.ImportPath}}: {{join .Imports " "}}' . | grep -E '(^| )net( |$)'
	exit 1
fi

echo "ok"
