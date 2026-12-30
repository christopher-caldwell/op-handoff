#!/bin/bash
# Start or resume the release explicitly requested by the maintainer.
set -euo pipefail
cd "$(dirname "$0")/.."

die() { echo "cut release: $*" >&2; exit 1; }
[[ $# -le 1 ]] || die 'usage: scripts/cut-release.sh [MAJOR.MINOR.PATCH]'
requested=${1:-}
requested=${requested#v}
version_pattern='^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$'
version_key() { local a b c; IFS=. read -r a b c <<< "$1"; printf '%09d%09d%09d' "$a" "$b" "$c"; }
next_patch() { local a b c; IFS=. read -r a b c <<< "$1"; printf '%s.%s.%d' "$a" "$b" "$((c + 1))"; }
[[ -z $requested || ( $requested =~ $version_pattern && $requested != 0.0.0 ) ]] || die 'use a release version like 0.0.1'
[[ "$(git branch --show-current)" == main ]] || die 'cut a release from main'
[[ -z "$(git status --porcelain)" ]] || die 'commit or park the changes before cutting a release'
[[ -s LICENSE ]] || die 'add the approved project LICENSE before publishing'
origin=$(git remote get-url --push origin 2>/dev/null) || die 'configure the public GitHub repository as origin first'
case "$origin" in
  https://github.com/*) repo=${origin#https://github.com/} ;;
  git@github.com:*) repo=${origin#git@github.com:} ;;
  *) die 'origin must be a GitHub HTTPS or SSH URL' ;;
esac
repo=${repo%.git}
[[ $repo =~ ^[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+$ ]] || die 'origin must identify a GitHub owner and repository'
[[ "$(gh repo view "$repo" --json isPrivate --jq .isPrivate)" == false ]] || die 'origin must be a public GitHub repository'

mkdir -p dist
lock=dist/.cut-release-lock
mkdir "$lock" 2>/dev/null || die 'a release is already running or left a lock; confirm it has stopped before clearing the lock'
trap 'rm -f "$lock/state" "$lock/error"; rmdir "$lock"' EXIT
pending=dist/.release-in-progress
head=$(git rev-parse HEAD)
remote=$(git ls-remote "$origin" refs/heads/main | cut -f1)
[[ -n $remote ]] || die 'push the reviewed initial main branch before the first release'
current=$(cat VERSION)
[[ $current =~ $version_pattern ]] || die 'VERSION must contain MAJOR.MINOR.PATCH'
release_commit=false
if [[ $(git log -1 --format=%s) == "Release v$current" ]]; then
  release_commit=true
fi
if [[ $head != "$remote" ]]; then
  [[ $release_commit == true && $(git rev-parse HEAD^) == "$remote" ]] || die 'sync main with origin; only the pending release bump may be ahead'
  # A release commit that is one ahead may contain only the reconciled version and its notes.
  while IFS= read -r change; do
    case "$change" in VERSION|"docs/releases/$current.md") ;; *) die 'the pending release commit contains unrelated changes' ;; esac
  done < <(git diff-tree --no-commit-id --name-only -r HEAD)
fi

release_status() {
  if gh release view "v$1" --repo "$repo" --json isDraft,assets \
    --jq 'if .isDraft then "draft:\(.assets | length)" else "public" end' 2> "$lock/error"; then
    return
  fi
  if grep -iq '^release not found$' "$lock/error"; then
    echo missing
    return
  fi
  cat "$lock/error" >&2
  die 'could not check the release status on GitHub'
}

if [[ -f $pending ]]; then
  read -r version pending_head < "$pending" || die 'could not read the release checkpoint'
  [[ "$pending_head" == "$head" && "$version" == "$current" ]] || die 'return to the pending release commit before resuming'
  [[ -z $requested || $requested == "$version" ]] || die "finish the pending v$version release first"
elif [[ -n $requested ]]; then
  version=$requested
elif [[ $release_commit == true && $current != 0.0.0 && $(release_status "$current") != public ]]; then
  version=$current
else
  version=$(next_patch "$current")
fi
[[ $version =~ $version_pattern && $version != 0.0.0 ]] || die 'select an explicit release version'
[[ $(version_key "$version") < $(version_key "$current") ]] && die 'the requested version precedes VERSION'

if [[ $version != "$current" ]]; then
  [[ "$head" == "$remote" ]] || die 'finish the pending version before choosing another'
  [[ $(release_status "$version") == missing ]] || die 'a GitHub release already exists for the requested version'
  [[ -z $(git ls-remote "$origin" "refs/tags/v$version") ]] || die 'the requested tag already exists on GitHub'
  ! git show-ref --verify --quiet "refs/tags/v$version" || die 'the requested tag already exists locally'
  notes="docs/releases/$version.md"
  mkdir -p docs/releases
  if [[ ! -f $notes ]]; then
    printf '# op-handoff %s\n\nDownload the macOS arm64 archive and checksum from this release. See the README for installation and run `op-handoff guide` for the embedded documentation.\n' "$version" > "$notes"
  fi
  printf '%s\n' "$version" > VERSION
  git add -- VERSION "$notes"
  git commit -m "Release v$version"
  head=$(git rev-parse HEAD)
fi
printf '%s %s\n' "$version" "$head" > "$lock/state"
mv -f "$lock/state" "$pending"
printf 'Release v%s from %s\n' "$version" "$head"

receipt="dist/op-handoff_${version}.prepared"
if [[ ! -s $receipt || $(head -n 1 "$receipt") != "$head" ]]; then
  state=$(release_status "$version")
  [[ $state == missing || $state == draft:0 ]] || die 'restore the original prepared files before resuming a release with uploaded assets'
  scripts/release.sh prepare
fi
if [[ "$head" != "$remote" ]]; then
  git push origin HEAD:refs/heads/main
fi
scripts/release.sh publish "$repo"
rm -f "$pending"
