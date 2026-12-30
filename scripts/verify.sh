#!/bin/bash
# Verify a release archive using only the extracted binary and macOS tools.
# Usage: scripts/verify.sh <archive.tar.gz> <version>
set -euo pipefail
archive=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
version=$2
die() { echo "verify: $*" >&2; exit 1; }
name="op-local_${version}_darwin_arm64"

(cd "$(dirname "$archive")" && shasum -a 256 -c "$(basename "$archive").sha256")
expected=$(printf '%s\n' "$name" "$name/INSTALL.md" "$name/THIRD_PARTY_LICENSES" "$name/op-local")
[[ "$(tar -tzf "$archive" | sed 's:/$::')" == "$expected" ]] || die "unexpected archive contents"

work=$(mktemp -d "$(dirname "$archive")/.verify.XXXXXX")
trap 'rm -rf "$work"' EXIT
mkdir "$work/x" "$work/home" "$work/tmp"
tar -xzf "$archive" -C "$work/x"
bin="$work/x/$name/op-local"
# No op, Go, Python or Homebrew: an empty environment with an empty PATH.
run() { (cd "$work/home" && env -i HOME="$work/home" TMPDIR="$work/tmp" PATH=/nonexistent "$bin" "$@"); }

[[ "$(run version)" == "op-local $version" ]] || die "version mismatch"
help=$(run help)
[[ $help == *'op-local guide'* ]] || die "help does not mention the guide"
pages=0
while read -r id; do
  run guide $id >/dev/null || die "guide page missing: $id"
  pages=$((pages + 1))
done < <(run guide --format json | sed -n 's/.*"id": "\(.*\)",/\1/p')
[[ $pages -ge 10 ]] || die "guide index is incomplete"
index=$(run guide); printf '%s\n' "${index%%$'\n'*}"
run check --self-test
code=0; run check --offline || code=$?
[[ $code == 3 ]] || die "unconfigured check returned $code"
otool -L "$bin" | tail -n +2 | awk '{print $1}' | grep -vE '^(/usr/lib/|/System/Library/)' && die "non-system library linked"
codesign --verify --strict "$bin"
echo "verified: $pages guide pages, system libraries only"
