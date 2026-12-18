#!/bin/bash
# Run from any directory. A wider check includes the smaller suite's coverage.
set -euo pipefail
cd "$(dirname "$0")/.."

usage() {
	echo "usage: scripts/check.sh dev [--both] [TestName ...] | checkpoint | release" >&2
	exit 2
}

mode=${1:-}
[[ -n "$mode" ]] || usage
shift
both=false
case "$mode" in
	dev)
		if [[ ${1:-} == --both ]]; then
			shift
			[[ $# -gt 0 ]] || usage
			both=true
		fi
		for name do
			[[ $name =~ ^Test[A-Za-z0-9_]+$ ]] || usage
		done
		;;
	checkpoint|release) [[ $# -eq 0 ]] || usage ;;
	*) usage ;;
esac

# Pin the checkout and ignore local test filters. An empty GOFLAGS would
# still inherit flags saved by go env -w, including a -run matching nothing.
export GOFLAGS=-mod=readonly
# Run external binaries and benchmarks separately.
unset PMO_E2E_PACKED PMO_TEST_BIN PMO_BENCH_REPO

# Go reports success even for an empty selection or a skipped test.
focused() {
	local IFS='|' report name
	report=$(go test -count=1 -v -run "^($*)$" ./internal/e2e) || {
		echo "$report" >&2
		exit 1
	}
	for name do
		if ! grep -q "^--- PASS: $name " <<<"$report"; then
			echo "$report" >&2
			echo "check: $name did not run to a pass" >&2
			exit 1
		fi
		echo "passed: $name"
	done
}

checks() {
	local packages unformatted
	go build -o bin/pmo ./cmd/pmo
	if [[ $mode == dev ]]; then
		packages=$(go list ./... | grep -v '/internal/e2e$')
		# Go import paths contain no spaces. Pass one argument per package.
		# shellcheck disable=SC2086
		go test -short $packages
		if [[ $# -gt 0 ]]; then
			focused "$@"
			if $both; then
				echo "check: packed fixtures"
				PMO_E2E_PACKED=1 focused "$@"
			fi
		fi
	else
		go test -count=1 ./...
		PMO_E2E_PACKED=1 go test -count=1 ./internal/e2e/
	fi
	go vet ./...
	unformatted=$(gofmt -l .)
	if [[ -n "$unformatted" ]]; then
		echo "check: gofmt needed for:" >&2
		echo "$unformatted" >&2
		exit 1
	fi
	bin/pmo check
	bin/pmo render --check
}

echo "check: $mode"
TIMEFORMAT='check: seven checks %3R s'
if [[ $mode == dev ]]; then
	TIMEFORMAT='check: development %3R s'
fi
time checks "$@"
if [[ $mode == release ]]; then
	TIMEFORMAT='check: shuffled race tests %3R s'
	time go test -count=1 -race -shuffle=on ./...
fi
echo "check: $mode checks passed"
