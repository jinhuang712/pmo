#!/bin/bash
# scripts/release.sh --dry-run <version>  prepare a disposable candidate and report
# scripts/release.sh <version>            tag the reviewed candidate already on main
# The caller's plan, index and commits stay untouched. This helper never pushes.
set -euo pipefail
mode=check
if [[ ${1:-} == --dry-run ]]; then
	mode=rehearse
	shift
fi
fail() {
	echo "release: $*" >&2
	exit 1
}
[[ $# == 1 && "$1" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] ||
	fail "usage: scripts/release.sh [--dry-run] <major.minor.patch>"
version=$1
tag=v$version
item=v${version//./-}
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

clean_main() {
	local branch dirty
	branch=$(git symbolic-ref --short HEAD) || fail "not on main"
	dirty=$(git status --porcelain)
	[[ "$branch" == main && -z "$dirty" ]] || fail "a live tag needs a clean main checkout"
}
before=$(git rev-parse HEAD)
[[ $(git rev-parse --is-shallow-repository) == false ]] || fail "full history is required to assess past acceptance"
if [[ "$mode" == check ]]; then
	clean_main
	[[ -n ${PMO_RELEASE_APPROVAL:-} ]] || fail "missing PMO_RELEASE_APPROVAL"
fi
if git show-ref --verify --quiet "refs/tags/$tag"; then
	fail "the tag $tag exists already"
fi
scratch=$(mktemp -d "${TMPDIR:-/tmp}/pmo-release.XXXXXX")
repo=$scratch/repo
git clone -q --no-hardlinks --no-checkout "$root" "$repo"
git -C "$repo" checkout -q -B main "$before"
git -C "$repo" config user.name "${GIT_AUTHOR_NAME:-$(git config user.name)}"
git -C "$repo" config user.email "${GIT_AUTHOR_EMAIL:-$(git config user.email)}"
cd "$repo"
go build -o bin/pmo ./cmd/pmo
bin/pmo list release --titles | cut -d ' ' -f 1 | grep -Fx -- "$item" >/dev/null ||
	fail "no release $item in the store"
if [[ "$mode" == rehearse ]]; then
	echo "release: dry run in $repo"
	manifests=(.claude-plugin/plugin.json .antigravity-plugin/plugin.json)
	sed -i.bak "s/\"version\": \"[0-9.]*\"/\"version\": \"$version\"/" "${manifests[@]}"
	sed -i.bak "s/^var Version = \".*\"/var Version = \"$version\"/" internal/cli/cli.go
	rm -f .claude-plugin/plugin.json.bak .antigravity-plugin/plugin.json.bak internal/cli/cli.go.bak
	go build -o bin/pmo ./cmd/pmo
	bin/pmo render >/dev/null
	git add -- "${manifests[@]}" internal/cli/cli.go
	git add -u -- '*.md'
	if ! git diff --cached --quiet; then
		git commit -q -m "Prepare $tag"
	fi
fi
git tag -a "$tag" -m "pmo $version"
git -c advice.detachedHead=false checkout -q --detach "$tag"
if ! scripts/release-preflight.sh "$mode" "$tag"; then
	# Only the disposable clone is rolled back. Keep its logs and work files.
	git tag -d "$tag" >/dev/null
	git checkout -q --detach "$before"
	fail "a check failed in $repo. No tag was created in the source checkout"
fi
if [[ "$mode" == rehearse ]]; then
	echo "release: rehearsal checks passed for $tag in $repo"
	echo "release: rehearsal only. No approval or verification recorded. Nothing published."
	exit 0
fi
cd "$root"
clean_main
[[ $(git rev-parse HEAD) == "$before" ]] || fail "main moved during preflight"
git tag -a "$tag" "$before" -m "pmo $version"
echo "release: tagged reviewed commit $before as $tag locally. Nothing pushed or published."
