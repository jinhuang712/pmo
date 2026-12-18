#!/bin/bash
# Read-only against the release service. Only a successful initial inspection
# may report "absent". Publication itself stays in the tag workflow.
set -euo pipefail
cd "$(dirname "$0")/.."
mode=${1:?expected inspect or confirm}
tag=${GITHUB_REF_NAME:?}
commit=${PMO_REVIEWED_COMMIT:?}
manifest=${PMO_BUILD_DIGEST:?}
export GH_REPO=${GITHUB_REPOSITORY:?}

fail() {
	echo "release: $*. Inspect the existing release before retrying." >&2
	exit 1
}

check_target() {
	local target remote dirty head object
	head=$(git rev-parse HEAD)
	dirty=$(git status --porcelain)
	target=$(git rev-parse --verify "refs/tags/$tag^{commit}")
	object=$(git rev-parse --verify "refs/tags/$tag")
	remote=$(git ls-remote --exit-code --tags origin "refs/tags/$tag")
	[[ -z $dirty && "$head" == "$commit" && "$target" == "$commit" &&
		"$remote" == "$object"$'\t'"refs/tags/$tag" ]] || fail "checkout or remote tag differs from the reviewed input"
}

inspect() {
	gh api --paginate --slurp 'repos/{owner}/{repo}/releases?per_page=100' |
		bin/releaseguard inspect "$tag" "$manifest"
}

[[ $mode == inspect || $mode == confirm ]] || fail "unknown receipt mode"
check_target
observed=$(inspect) || fail "could not establish publication state"
# A just-created release can take a moment to appear. Never issue another
# write in the same attempt, even if both reads come back empty.
if [[ $observed == absent && ( $mode == confirm || ${GITHUB_RUN_ATTEMPT:-1} != 1 ) ]]; then
	sleep 1
	observed=$(inspect) || fail "could not confirm publication state"
fi
if [[ $observed == absent ]]; then
	[[ $mode == inspect ]] || fail "no release visible after the attempt"
	check_target
	echo absent
	exit 0
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
files="$tmp/${tag#v}"
mkdir "$files"
gh release download "$tag" --dir "$files" >&2
for name in checksums.txt pmo_{darwin,linux}_{amd64,arm64}.tar.gz; do
	cmp -s "dist/$name" "$files/$name" || fail "$name differs from the reviewed build"
done

# Exercise the installer on these bytes with a fresh target, without
# passing the publishing credentials to the installed program.
env -i PATH="$PATH" HOME="$tmp" PMO_INSTALL_DIR="$tmp/bin" PMO_VERSION="$tag" \
	PMO_RELEASES="file://$tmp" sh install.sh >&2
version=$(env -i PATH="$PATH" HOME="$tmp" "$tmp/bin/pmo" version)
[[ $version == "pmo ${tag#v} "* ]] || fail "installed version does not match $tag"
latest=$(inspect) || fail "could not confirm publication"
[[ "$latest" == "$observed" ]] || fail "publication changed during download"
check_target
{
	echo "Release receipt for $tag at $commit"
	if [[ $mode == inspect ]]; then
		echo "Reconciled an existing release without uploading."
	else
		echo "Confirmed publication after this attempt."
	fi
	echo "Final release verification remains pending."
	echo "Manifest SHA-256 $manifest"
	echo "$observed"
	cat dist/checksums.txt
	echo "Installed on $(uname -sm) — $version"
} | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}" >&2
echo complete
