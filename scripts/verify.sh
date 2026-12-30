#!/bin/bash
# Verify a release archive using only the extracted binary and macOS tools.
# Usage: scripts/verify.sh <archive.tar.gz> <version>
set -euo pipefail
archive=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
version=$2
die() { echo "verify: $*" >&2; exit 1; }
name="op-handoff_${version}_darwin_arm64"

(cd "$(dirname "$archive")" && shasum -a 256 -c "$(basename "$archive").sha256")
expected=$(printf '%s\n' "$name" "$name/INSTALL.md" "$name/THIRD_PARTY_LICENSES" "$name/op-handoff")
actual=$(tar -tzf "$archive" | sed 's:/$::')
[[ "$actual" == "$expected" || "$actual" == "$expected"$'\n'"$name/LICENSE" ]] || die "unexpected archive contents"

work=$(mktemp -d "$(dirname "$archive")/.verify.XXXXXX")
trap 'rm -rf "$work"' EXIT
mkdir "$work/x" "$work/home" "$work/tmp"
tar -xzf "$archive" -C "$work/x"
bin="$work/x/$name/op-handoff"
# No op, Go, Python or Homebrew: an empty environment with an empty PATH.
run() { (cd "$work/home" && env -i HOME="$work/home" TMPDIR="$work/tmp" PATH=/nonexistent "$bin" "$@"); }

[[ "$(run version)" == "op-handoff $version" ]] || die "version mismatch"
help=$(run help)
[[ $help == *'op-handoff guide'* ]] || die "help does not mention the guide"
pages=0
while read -r id; do
  run guide $id >/dev/null || die "guide page missing: $id"
  pages=$((pages + 1))
done < <(run guide --format json | sed -n 's/.*"id": "\(.*\)",/\1/p')
[[ $pages -ge 10 ]] || die "guide index is incomplete"
index=$(run guide); printf '%s\n' "${index%%$'\n'*}"
guide_help=$(run guide --help)
[[ $guide_help == *'Usage: op-handoff guide'* && $guide_help == *'op-handoff guide agents quickstart'* ]] || die "guide help is not discoverable"
[[ ! -e "$work/home/.config" ]] || die "the guide created configuration"
run check --self-test
code=0; run check --offline || code=$?
[[ $code == 3 ]] || die "unconfigured check returned $code"
mkdir -p "$work/home/.config/op-handoff"
printf '%s\n' '{invalid' > "$work/home/.config/op-handoff/config.json"
run guide agents quickstart >/dev/null || die "the guide depends on valid configuration"
[[ "$(cat "$work/home/.config/op-handoff/config.json")" == '{invalid' ]] || die "the guide changed configuration"
otool -L "$bin" | tail -n +2 | awk '{print $1}' | grep -vE '^(/usr/lib/|/System/Library/)' && die "non-system library linked"
codesign --verify --strict "$bin"
echo "verified: $pages guide pages, system libraries only"
