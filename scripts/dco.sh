#!/bin/sh
# Copyright the gapdiff contributors.
# SPDX-License-Identifier: Apache-2.0

# Check that every commit in a range carries its author's sign-off, the
# line by which the author certifies the Developer Certificate of Origin.
#
#   scripts/dco.sh <base> <head>    check the commits in <base>..<head>
#
# The line is "Signed-off-by: Name <email>" with the name and email of the
# commit's author, and "git commit -s" writes it. A merge commit needs none.
# Neither does a commit of a bot, an author whose name ends in "[bot]",
# because a bot cannot certify anything.
set -eu
cd "$(dirname "$0")/.."

if [ $# -ne 2 ]; then
	echo "usage: scripts/dco.sh <base> <head>" >&2
	exit 2
fi

missing=0
for commit in $(git rev-list --no-merges "$1..$2"); do
	author=$(git show -s --format='%an <%ae>' "$commit")
	case $(git show -s --format='%an' "$commit") in
	*'[bot]') continue ;;
	esac
	if ! git show -s --format='%(trailers:key=Signed-off-by,valueonly)' "$commit" |
		grep -qxF "$author"; then
		echo "no \"Signed-off-by: $author\": $(git show -s --format='%h %s' "$commit")"
		missing=$((missing + 1))
	fi
done

if [ "$missing" -ne 0 ]; then
	echo "$missing commits lack the sign-off. Add it with: git rebase --signoff $1" >&2
	exit 1
fi
