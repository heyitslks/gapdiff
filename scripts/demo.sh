#!/bin/sh
# Copyright the gapdiff contributors.
# SPDX-License-Identifier: Apache-2.0

# Records docs/demo.gif: two terminals side by side, one per host, that
# compare two copies of a Helm values file with gapdiff.
#
# The file is valkey/values.yaml of github.com/valkey-io/valkey-helm at a fixed
# commit. The script downloads it and commits no copy of it. The online host
# has the file as published. The airgapped host has two changed lines.
#
# Needs vhs, ttyd, ffmpeg, curl and Go, and network access for the download.
set -eu
cd "$(dirname "$0")/.."

commit=c1f326f2c8f3a42d6f78906ba6ae77dda99a57a9
url=https://raw.githubusercontent.com/valkey-io/valkey-helm/$commit/valkey/values.yaml
sum=45ec0a3b4baec70d6a13b2d8ea5247e30bf4b4fb0d6ca4e8d6b91fc6b9bd0a12

# The keys that both people press, in order. The harness of
# .claude/skills/verify-gapdiff finds them: `verify pair` on the two files
# prints one verdict per step. A j moves the cursor in a realign step.
keys="d d s d d d d j s d d s s d j s s"

for tool in vhs ttyd ffmpeg curl go; do
	if ! command -v "$tool" >/dev/null; then
		echo "demo.sh needs $tool" >&2
		exit 1
	fi
done

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir "$work/bin" "$work/online" "$work/airgapped"
curl -sSfL -o "$work/online/values.yaml" "$url"
if command -v sha256sum >/dev/null; then
	got=$(sha256sum "$work/online/values.yaml" | cut -d ' ' -f 1)
else
	got=$(shasum -a 256 "$work/online/values.yaml" | cut -d ' ' -f 1)
fi
if [ "$got" != "$sum" ]; then
	echo "values.yaml has SHA-256 $got, want $sum" >&2
	exit 1
fi
sed -e '9s/registry: "docker.io"/registry: "registry.corp.internal:5000"/' \
	-e '16s/tag: ""/tag: "9.0.1"/' \
	"$work/online/values.yaml" >"$work/airgapped/values.yaml"
if [ "$(diff "$work/online/values.yaml" "$work/airgapped/values.yaml" | grep -c '^>')" != 2 ]; then
	echo "the two changes did not apply" >&2
	exit 1
fi

CGO_ENABLED=0 go build -o "$work/bin/gapdiff" .

# settings prints the settings that every tape shares. The width gives gapdiff
# 67 columns. Below 60 it takes no answer.
settings() {
	cat <<-EOF
		Set Shell bash
		Set FontSize 16
		Set Width 740
		Set Padding 20
		Set Framerate 12
		Set TypingSpeed 60ms
		Set Theme "Catppuccin Mocha"
	EOF
}

# label writes a tape that takes a picture of one line of text. The picture
# goes above a recording, where it stays while gapdiff fills the terminal.
# The sleep keeps the shell prompt out of the picture.
label() {
	settings
	cat <<-EOF
		Set Height 62
		Hide
		Type "tput civis; clear; printf '$1'; sleep 9"
		Enter
		Sleep 1s
		Show
		Screenshot "$2"
		Sleep 500ms
	EOF
}

# session writes the tape of one host. Both hosts get the same keys and the
# same pauses, so the two recordings stay in step.
session() {
	settings
	cat <<-EOF
		Set Height 440
		Output "$3"
		Hide
		Type "cd $work/$2 && PATH=$work/bin:\$PATH && PS1='ops@$1:~/valkey\$ ' && clear"
		Enter
		Sleep 1s
		Show
		Sleep 1s
		Type "gapdiff values.yaml"
		Sleep 500ms
		Enter
		Sleep 3s
	EOF
	for key in $keys; do
		echo "Type \"$key\""
		case $key in
		j) echo "Sleep 1300ms" ;;
		*) echo "Sleep 1100ms" ;;
		esac
	done
	cat <<-EOF
		Sleep 2s
		Type "n"
		Sleep 3s
		Type "q"
		Sleep 4s
	EOF
}

label '\033[32m●\033[0m online host \033[2mbuild-01\033[0m' "$work/online.png" >"$work/online-label.tape"
label '\033[31m●\033[0m airgapped host \033[2mvault-07\033[0m' "$work/airgapped.png" >"$work/airgapped-label.tape"
session build-01 online "$work/online.gif" >"$work/online.tape"
session vault-07 airgapped "$work/airgapped.gif" >"$work/airgapped.tape"

pids=
for tape in online-label airgapped-label online airgapped; do
	echo "record $tape"
	vhs "$work/$tape.tape" >"$work/$tape.log" 2>&1 &
	pids="$pids $tape:$!"
done
failed=0
for job in $pids; do
	wait "${job#*:}" || {
		cat "$work/${job%:*}.log" >&2
		failed=1
	}
done
[ "$failed" = 0 ] || exit 1

mkdir -p docs
ffmpeg -loglevel error -y \
	-i "$work/online.gif" -i "$work/airgapped.gif" \
	-i "$work/online.png" -i "$work/airgapped.png" \
	-filter_complex "
		[2:v][0:v]vstack[left];
		[3:v][1:v]vstack[right];
		[left]pad=iw+2:ih:0:0:color=0x45475a[left];
		[left][right]hstack=shortest=1,split[a][b];
		[a]palettegen=stats_mode=diff[palette];
		[b][palette]paletteuse=dither=none" \
	docs/demo.gif

echo "wrote docs/demo.gif"
