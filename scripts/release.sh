#!/bin/bash
# Makes the release commit of pmo and its tag, here, and runs every check on the tag before anything is pushed.
#
#   scripts/release.sh <version>             such as 0.1.12, without a v
#   scripts/release.sh --dry-run <version>   rehearse in a scratch clone without recording any passes
#
# Both paths set the version and create a local tag. Only the live path writes acceptance records.
# The script clones the repository at that tag and runs the seven checks and the race run there, from a
# cleared test cache. A build that stands on a tag behaves otherwise than one between tags (Go records the tag), and
# CI checks out the tag, so the checks run where CI runs them, before the tag is public. When a check fails, the tag
# and the commit are taken back, and the repository is as it was. It never pushes: it prints the commands that do.
#
# A rehearsal reports open conditions after the build. A live release requires a prior review of the docs.
set -euo pipefail

dry=false
if [ "${1:-}" = "--dry-run" ]; then
	dry=true
	shift
fi
version=${1:?usage: scripts/release.sh [--dry-run] <version>}
tag=v$version
item=v${version//./-}
root=$(cd "$(dirname "$0")/.." && pwd)
scratch=$(mktemp -d "${TMPDIR:-/tmp}/pmo-release.XXXXXX")

fail() {
	echo "release: $*" >&2
	exit 1
}

if $dry; then
	git clone -q --no-hardlinks "$root" "$scratch/repo"
	git -C "$scratch/repo" checkout -q -B main # a dry run tries the commit it starts from as if it were main
	git -C "$scratch/repo" config user.name "${GIT_AUTHOR_NAME:-$(git -C "$root" config user.name)}"
	git -C "$scratch/repo" config user.email "${GIT_AUTHOR_EMAIL:-$(git -C "$root" config user.email)}"
	root=$scratch/repo
	echo "release: dry run in $root"
fi
cd "$root"

[ "$(git rev-parse --abbrev-ref HEAD)" = main ] || fail "not on main"
[ -z "$(git status --porcelain)" ] || fail "the working tree has changes: commit or put them aside first"
! git rev-parse -q --verify "refs/tags/$tag" >/dev/null || fail "the tag $tag exists already"
go build -o bin/pmo ./cmd/pmo
pmo=bin/pmo
# A prefix, former ID or title that show resolves is not the release for this tag.
$pmo list release --titles 2>/dev/null | cut -d ' ' -f 1 | grep -Fx -- "$item" >/dev/null ||
	fail "no release $item in the store: add it with pmo add release $tag --id $item"
if ! $dry; then
	$pmo show "$item" --select links --whole 2>/dev/null | grep "must-pass  stage-readme-doc-alignment .* result=met" >/dev/null ||
		fail "the review of the docs is not linked to $item as met: review them, then pmo link $item must-pass stage-readme-doc-alignment result=met"
fi

before=$(git rev-parse HEAD)
undo() {
	git tag -d "$tag" >/dev/null 2>&1 || true
	git reset -q --hard "$before"
	echo "release: a check failed; the tag and the release commit are taken back, and the repository is as it was" >&2
}

sed -i.bak "s/\"version\": \"[0-9.]*\"/\"version\": \"$version\"/" .claude-plugin/plugin.json .antigravity-plugin/plugin.json
sed -i.bak "s/^var Version = \".*\"/var Version = \"$version\"/" internal/cli/cli.go
rm -f .claude-plugin/plugin.json.bak .antigravity-plugin/plugin.json.bak internal/cli/cli.go.bak
go build -o bin/pmo ./cmd/pmo
if ! $dry; then
	$pmo -q link "$item" must-pass repo-seven-checks result=met >/dev/null
	$pmo -q set "$item" status=verified \
		proof="git tag $tag; the seven checks and go test -race -shuffle=on passed in a clone standing on the tag, $(date +%F)" >/dev/null
fi
$pmo render >/dev/null
git add -A .claude-plugin/plugin.json .antigravity-plugin/plugin.json internal/cli/cli.go project.pmo
git add -u -- '*.md'
git commit -q -m "Release $tag"
git tag -a "$tag" -m "pmo $version"
echo "release: committed and tagged $tag here; checking it in a clone that stands on the tag"

clone=$scratch/at-tag
git clone -q --no-hardlinks --no-checkout "$root" "$clone"
git -C "$clone" -c advice.detachedHead=false checkout -q "$tag"
if ! (cd "$clone" && "$root/scripts/release-checks.sh"); then
	undo
	echo "release: the clone where it failed is $clone" >&2
	exit 1
fi
rm -rf "$clone"

if $dry; then
	echo "release: rehearsal checks passed for $tag in $root"
	if $pmo check "$item" --delivery; then
		echo "release: no outstanding delivery conditions reported"
	else
		code=$?
		[ "$code" = 4 ] || fail "could not assess $item (exit $code)"
		echo "release: delivery conditions remain open for $tag"
	fi
	echo "release: rehearsal only. No approval or verification recorded. Nothing published."
	exit 0
fi
rm -rf "$scratch"
cat <<EOF
release: every check passed on $tag. Nothing is pushed. To publish it:

  git push origin main && git push origin $tag

then watch the release run, download an archive, check its checksum and run pmo version.
EOF
