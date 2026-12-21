#!/bin/bash
# Common entry point for the isolated rehearsal, the local tag check and CI.
# No step here edits the plan, creates refs or contacts the publisher.
set -euo pipefail
cd "$(dirname "$0")/.."
mode=${1:?expected rehearse, check or guard}
tag=${2:?expected tag}
case "$mode" in
	check|rehearse|guard) ;;
	*) echo "release: invalid preflight mode" >&2; exit 1 ;;
esac
[[ "$tag" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || {
	echo "release: invalid version tag" >&2
	exit 1
}

commit=$(git rev-parse HEAD)
[[ $(git rev-parse --is-shallow-repository) == false ]] || {
	echo "release: full history is required to assess past acceptance" >&2
	exit 1
}
check_inputs() {
	local target head dirty
	target=$(git rev-parse --verify "refs/tags/$tag^{commit}")
	head=$(git rev-parse HEAD)
	dirty=$(git status --porcelain)
	if [[ "$target" != "$commit" || "$head" != "$commit" || -n "$dirty" ]]; then
		echo "release: checkout does not match the clean tag $tag at $commit" >&2
		exit 1
	fi
}
check_inputs
echo "release: checking $tag at $commit"
# No test receives approval by inheritance from this invocation.
approval=${PMO_RELEASE_APPROVAL:-}
unset PMO_RELEASE_APPROVAL
guard_mode=$mode
if [[ "$mode" == guard ]]; then
	# Used by the release workflow only after its parallel gate jobs pass.
	guard_mode=check
else
	scripts/release-checks.sh
	check_inputs
fi
go build -o bin/releaseguard ./scripts/releaseguard
PMO_RELEASE_APPROVAL="$approval" bin/releaseguard "$guard_mode" "$tag" "$commit"
check_inputs
