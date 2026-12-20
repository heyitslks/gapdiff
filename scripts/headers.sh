#!/bin/sh
# Copyright the gapdiff contributors.
# SPDX-License-Identifier: Apache-2.0

# Check that every source file starts with the copyright line and the
# license line.
#
#   scripts/headers.sh         list the files without the two lines, and fail
#   scripts/headers.sh -fix    add the two lines to those files
#
# A source file is a tracked .go, .sh or .yml file, or a tracked file whose
# first line is a shebang. The two lines go above everything except the
# shebang, with one empty line after them.
set -eu
cd "$(dirname "$0")/.."

copyright='Copyright the gapdiff contributors.'
license='SPDX-License-Identifier: Apache-2.0'

case "${1:-}" in
'') fix=0 ;;
-fix) fix=1 ;;
*)
	echo "usage: scripts/headers.sh [-fix]" >&2
	exit 2
	;;
esac

missing=0
for file in $(git ls-files); do
	case "$file" in
	*.go) mark='//' ;;
	*.sh | *.yml) mark='#' ;;
	*)
		[ "$(head -c 2 "$file")" = '#!' ] || continue
		mark='#'
		;;
	esac
	first=1
	[ "$(head -c 2 "$file")" = '#!' ] && first=2
	if [ "$(sed -n "${first}p" "$file")" = "$mark $copyright" ] &&
		[ "$(sed -n "$((first + 1))p" "$file")" = "$mark $license" ]; then
		continue
	fi
	if [ "$fix" -eq 0 ]; then
		echo "$file"
		missing=1
		continue
	fi
	new=$(mktemp)
	{
		[ "$first" -eq 2 ] && sed -n 1p "$file"
		echo "$mark $copyright"
		echo "$mark $license"
		echo
		sed -n "${first},\$p" "$file"
	} >"$new"
	# Write through the old file, so that it keeps its mode.
	cat "$new" >"$file"
	rm -f "$new"
	echo "added the header to $file"
done

if [ "$missing" -eq 1 ]; then
	echo "The files above lack the copyright and license lines. Run scripts/headers.sh -fix." >&2
	exit 1
fi
