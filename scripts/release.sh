#!/bin/bash
# Prepare locally, then publish the exact verified assets after review.
set -euo pipefail
cd "$(dirname "$0")/.."

die() { echo "release: $*" >&2; exit 1; }
usage() {
  echo 'Usage: scripts/release.sh prepare [version] | publish OWNER/REPO'
  echo 'Prepare builds on this Mac. Publish uses the prepared files and opens or resumes a GitHub draft.'
}

case "${1:-}" in
  prepare) [[ $# -le 2 ]] || die 'prepare takes at most one version' ;;
  publish) [[ $# == 2 && $2 =~ ^[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+$ ]] || die 'publish needs OWNER/REPO' ;;
  -h|--help) usage; exit 0 ;;
  *) usage >&2; exit 2 ;;
esac

version=$(cat VERSION)
if [[ $1 == prepare && -n ${2:-} ]]; then version=${2#v}; fi
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die 'VERSION must be MAJOR.MINOR.PATCH'
tag="v$version"
artifact="op-handoff_${version}_darwin_arm64.tar.gz"
assets=("$artifact" "$artifact.sha256")
receipt="dist/op-handoff_${version}.prepared"
head=$(git rev-parse HEAD)
[[ -z "$(git status --porcelain)" ]] || die 'use a clean checkout'

if [[ $1 == prepare ]]; then
  scripts/package.sh "$version"
  [[ "$(git rev-parse HEAD)" == "$head" && -z "$(git status --porcelain)" ]] || die 'source changed during preparation'
  staged_receipt=$(mktemp "dist/.prepared.XXXXXX")
  trap 'rm -f "$staged_receipt"' EXIT
  { printf '%s\n' "$head"; (cd dist && shasum -a 256 "${assets[@]}"); } > "$staged_receipt"
  mv -f "$staged_receipt" "$receipt"
  printf 'Prepared %s from %s.\n' "$tag" "$head"
  exit 0
fi

repo=$2
[[ $version != 0.0.0 ]] || die '0.0.0 is reserved for development'
notes="docs/releases/$version.md"
[[ -s LICENSE && -s "$notes" ]] || die 'add the approved project LICENSE and release notes first'
[[ -s "$receipt" ]] || die 'run scripts/release.sh prepare first'
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/prepared" "$work/download" "$work/public"
cp "$receipt" "$work/receipt"
[[ "$(head -n 1 "$work/receipt")" == "$head" ]] || die 'the prepared files belong to a different commit'
for asset in "${assets[@]}"; do
  cp "dist/$asset" "$work/prepared/$asset"
done
expected_receipt=$({ printf '%s\n' "$head"; (cd "$work/prepared" && shasum -a 256 "${assets[@]}"); })
[[ "$(cat "$work/receipt")" == "$expected_receipt" ]] || die 'prepared assets do not match their receipt'
tar -xOzf "$work/prepared/$artifact" "${artifact%.tar.gz}/LICENSE" | cmp -s LICENSE - || die 'the archive must include the approved LICENSE'
scripts/verify.sh "$work/prepared/$artifact" "$version"

origin=$(git remote get-url --push origin)
case "$origin" in
  "https://github.com/$repo"|"https://github.com/$repo.git"|"git@github.com:$repo"|"git@github.com:$repo.git") ;;
  *) die 'the origin push URL does not match the requested GitHub repository' ;;
esac
[[ "$(git ls-remote "$origin" refs/heads/main | cut -f1)" == "$head" ]] || die 'push the reviewed commit to origin/main first'
[[ "$(gh repo view "$repo" --json isPrivate --jq .isPrivate)" == false ]] || die 'the destination must be a public GitHub repository'

tag_ref="refs/tags/$tag"
tag_commit() {
  git ls-remote "$origin" "$tag_ref" "$tag_ref^{}" |
    awk -v tag="$tag_ref" '$2 == tag { direct = $1 } $2 == tag "^{}" { peeled = $1 } END { print peeled ? peeled : direct }'
}
remote=$(tag_commit)
if [[ -n $remote && $remote != "$head" ]]; then
  die 'the remote tag points to a different commit'
fi

release_status() {
  gh release view "$tag" --repo "$repo" --json isDraft,assets \
    --jq '(.isDraft | if . then "draft" else "public" end), (.assets[].name)' > "$work/release"
}
if ! release_status 2> "$work/error"; then
  if ! grep -iq '^release not found$' "$work/error"; then
    cat "$work/error" >&2
    die 'could not check the release on GitHub'
  fi
  if [[ -z $remote ]]; then
    if git show-ref --verify --quiet "$tag_ref"; then
      [[ "$(git rev-parse "$tag_ref^{commit}")" == "$head" ]] || die 'the local tag points to a different commit'
    else
      git tag -a "$tag" -m "op-handoff $version"
    fi
    git push origin "$tag_ref"
  fi
  [[ "$(tag_commit)" == "$head" ]] || die 'the remote tag does not match the prepared commit'
  gh release create "$tag" --repo "$repo" --draft --verify-tag --notes-file "$notes"
  release_status
fi
[[ "$(tag_commit)" == "$head" ]] || die 'the remote tag does not match the prepared commit'
state=$(head -n 1 "$work/release")
[[ $state == draft || $state == public ]] || die 'unexpected release status from GitHub'
listed=$(tail -n +2 "$work/release")
while IFS= read -r name; do
  case "$name" in
    ''|"$artifact"|"$artifact.sha256") ;;
    *) die 'the GitHub release has an asset outside the prepared set' ;;
  esac
done <<< "$listed"
missing=()
for asset in "${assets[@]}"; do
  if grep -Fxq "$asset" <<< "$listed"; then
    gh release download "$tag" --repo "$repo" --dir "$work/download" --pattern "$asset"
    cmp -s "$work/prepared/$asset" "$work/download/$asset" || die "existing GitHub asset differs: $asset"
  else
    missing+=("$work/prepared/$asset")
  fi
done
if [[ $state == draft ]]; then
  if (( ${#missing[@]} > 0 )); then
    gh release upload "$tag" --repo "$repo" "${missing[@]}"
    for path in "${missing[@]}"; do
      asset=${path##*/}
      gh release download "$tag" --repo "$repo" --dir "$work/download" --pattern "$asset"
      cmp -s "$path" "$work/download/$asset" || die "draft upload verification failed: $asset"
    done
  fi
  gh release edit "$tag" --repo "$repo" --draft=false --latest --verify-tag
else
  (( ${#missing[@]} == 0 )) || die 'the published release is missing assets'
fi
for asset in "${assets[@]}"; do
  curl -fsSL --retry 4 --retry-all-errors "https://github.com/$repo/releases/download/$tag/$asset" -o "$work/public/$asset"
  cmp -s "$work/prepared/$asset" "$work/public/$asset" || die "public asset differs: $asset"
done
printf 'Verified https://github.com/%s/releases/tag/%s\n' "$repo" "$tag"
