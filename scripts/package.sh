#!/bin/bash
# Build, package and verify a release candidate. Publishes nothing.
# Usage: scripts/package.sh [version|vX.Y.Z] [--allow-dirty]
set -euo pipefail
cd "$(dirname "$0")/.."

version=$(cat VERSION)
allow_dirty=
for arg in "$@"; do
  case "$arg" in
    --allow-dirty) allow_dirty=1 ;;
    *) version=${arg#v} ;;
  esac
done
die() { echo "package: $*" >&2; exit 1; }
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || die "invalid version"
[[ "$(uname -sm)" == "Darwin arm64" ]] || die "build on an Apple Silicon Mac"
export GOTOOLCHAIN=local
if [[ -x .toolchain/go/bin/go && "$(.toolchain/go/bin/go version | awk '{print $3}')" == go1.27.5 ]]; then
  export GOROOT="$PWD/.toolchain/go" GOPATH="$PWD/.toolchain/gopath"
  export GOCACHE="$PWD/.toolchain/gocache" GOMODCACHE="$PWD/.toolchain/gopath/pkg/mod"
  export PATH="$GOROOT/bin:$PATH"
fi
[[ "$(go env GOVERSION)" == "go1.27.5" ]] || die "Go 1.27.5 is required"
if [[ -z "$allow_dirty" ]]; then
  [[ -z "$(git status --porcelain)" ]] || die "commit changes first (or pass --allow-dirty)"
  if git rev-parse -q --verify "refs/tags/v$version" >/dev/null; then
    [[ "$(git rev-parse "v$version^{commit}")" == "$(git rev-parse HEAD)" ]] || die "v$version is tagged at another commit"
  fi
fi

export CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 GOTOOLCHAIN=local GOFLAGS=-mod=readonly
export MACOSX_DEPLOYMENT_TARGET=13.0 ZERO_AR_DATE=1
export CGO_CFLAGS="-O2 -mmacosx-version-min=13.0" CGO_LDFLAGS="-O2 -mmacosx-version-min=13.0"
go mod verify
go vet ./...
go test ./...
deps=$(go list -deps ./cmd/op-handoff)
[[ $deps != *internal/fixture* ]] || die "fixture code is linked into the release"

name="op-handoff_${version}_darwin_arm64"
mkdir -p dist
rm -rf "dist/$name" "dist/$name.tar.gz" "dist/$name.tar.gz.sha256"
mkdir "dist/$name"
go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$version" -o "dist/$name/op-handoff" ./cmd/op-handoff
codesign --verify --strict "dist/$name/op-handoff"

"dist/$name/op-handoff" guide install macos > "dist/$name/INSTALL.md"
{
  echo "Third-party software linked into op-handoff."
  echo; echo "=== Go standard library and runtime ==="; cat "$(go env GOROOT)/LICENSE"
  go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/op-handoff | sort -u |
    while read -r module ver dir; do
      echo; echo "=== $module $ver ==="
      found=
      for f in "$dir"/LICENSE* "$dir"/NOTICE* "$dir"/COPYING*; do
        [[ -f "$f" ]] && { cat "$f"; found=1; }
      done
      [[ -n "$found" ]] || die "no license file for $module"
    done
} > "dist/$name/THIRD_PARTY_LICENSES"

# Fixed order, owner and timestamps make the archive reproducible.
chmod 0755 "dist/$name" "dist/$name/op-handoff"
chmod 0644 "dist/$name/INSTALL.md" "dist/$name/THIRD_PARTY_LICENSES"
files=("$name" "$name/INSTALL.md" "$name/THIRD_PARTY_LICENSES" "$name/op-handoff")
if [[ -f LICENSE ]]; then
  install -m 0644 LICENSE "dist/$name/LICENSE"
  files+=("$name/LICENSE")
fi
TZ=UTC touch -t 202601010000 "dist/$name"/* "dist/$name"
(cd dist && COPYFILE_DISABLE=1 tar --format ustar --uid 0 --gid 0 --uname root --gname wheel \
  --no-mac-metadata --no-xattrs --no-recursion -cf - "${files[@]}" | gzip -n -9 > "$name.tar.gz")
(cd dist && shasum -a 256 "$name.tar.gz" > "$name.tar.gz.sha256")
rm -rf "dist/$name"

scripts/verify.sh "dist/$name.tar.gz" "$version"
echo "commit:  $(git rev-parse HEAD 2>/dev/null || echo none)$([[ -n "$(git status --porcelain)" ]] && echo ' (dirty)')"
echo "archive: $PWD/dist/$name.tar.gz"
echo "sha256:  $(cut -d' ' -f1 "dist/$name.tar.gz.sha256")"
