#!/bin/bash
# Run one parallel CI slice of the repository checks. Together the slices
# cover every check of scripts/check.sh without skipping or duplicating tests.
set -euo pipefail
cd "$(dirname "$0")/.."

usage() {
	echo "usage: scripts/ci-check.sh core [checkpoint|full] | e2e-packed [<shard>/<total>] [checkpoint|full] | e2e <shard>/<total> [checkpoint|full] | race-core | race-pack | race-e2e <shard>/<total>" >&2
	exit 2
}

slice=${1:-}
[[ -n "$slice" ]] || usage
shift

export GOFLAGS=-mod=readonly
unset PMO_E2E_PACKED PMO_TEST_BIN PMO_BENCH_REPO
export PMO_REQUIRE_BROWSER=1

parse_suite() {
	local suite=${1:-full}
	case "$suite" in
		checkpoint|full) printf '%s\n' "$suite" ;;
		*) usage ;;
	esac
}

parse_shard() {
	local spec=${1:-}
	[[ "$spec" =~ ^([1-9][0-9]*)/([1-9][0-9]*)$ ]] || usage
	shard=${BASH_REMATCH[1]}
	total=${BASH_REMATCH[2]}
	(( shard <= total )) || usage
}

build_pmo() {
	go build -o bin/pmo ./cmd/pmo
	export PMO_E2E_BUILD="$PWD/bin/pmo"
}

shard_pattern() {
	local shard=$1 total=$2 list_flag=${3:-}
	local raw tests bad pattern
	if [[ -n "$list_flag" ]]; then
		raw=$(go test "$list_flag" -list '.' ./internal/e2e)
	else
		raw=$(go test -list '.' ./internal/e2e)
	fi
	tests=$(printf '%s\n' "$raw" | grep -vE '^(ok|\?)[[:space:]]' | LC_ALL=C sort)
	[[ -n "$tests" ]] || {
		echo "ci-check: no tests discovered in ./internal/e2e" >&2
		exit 1
	}
	bad=$(printf '%s\n' "$tests" | grep -vE '^Test[A-Za-z0-9_]+$' || true)
	if [[ -n "$bad" ]]; then
		echo "ci-check: unexpected test entries in ./internal/e2e:" >&2
		echo "$bad" >&2
		exit 1
	fi
	pattern=$(printf '%s\n' "$tests" | awk -v shard="$shard" -v total="$total" '
		(NR - 1) % total == (shard - 1) {
			printf "%s%s", (n++ ? "|" : ""), $0
		}
		END { if (n > 0) printf "\n" }
	')
	[[ -n "$pattern" ]] || {
		echo "ci-check: shard $shard/$total selected no tests" >&2
		exit 1
	}
	printf '%s\n' "$pattern"
}

run_core() {
	local suite=$1 packages unformatted
	local flags=(-count=1)
	if [[ "$suite" == checkpoint ]]; then
		flags+=(-short)
	fi
	build_pmo
	packages=$(go list ./... | grep -v '/internal/e2e$')
	# shellcheck disable=SC2086
	go test "${flags[@]}" $packages
	go vet ./...
	unformatted=$(gofmt -l .)
	if [[ -n "$unformatted" ]]; then
		echo "ci-check: gofmt needed for:" >&2
		echo "$unformatted" >&2
		exit 1
	fi
	bin/pmo check
	bin/pmo render --check
}

run_e2e_packed() {
	local suite=$1 shard=${2:-} total=${3:-} pattern
	local flags=(-count=1)
	if [[ "$suite" == checkpoint ]]; then
		flags+=(-short)
	fi
	build_pmo
	if [[ -n "$shard" ]]; then
		pattern=$(shard_pattern "$shard" "$total")
		PMO_E2E_PACKED=1 go test "${flags[@]}" -run "^(${pattern})$" ./internal/e2e/
	else
		PMO_E2E_PACKED=1 go test "${flags[@]}" ./internal/e2e/
	fi
}

run_e2e_shard() {
	local shard=$1 total=$2 suite=$3 pattern
	local flags=(-count=1)
	if [[ "$suite" == checkpoint ]]; then
		flags+=(-short)
	fi
	build_pmo
	pattern=$(shard_pattern "$shard" "$total")
	go test "${flags[@]}" -run "^(${pattern})$" ./internal/e2e/
}

run_race_core() {
	local packages
	packages=$(go list ./... | grep -Ev '/internal/(e2e|pack)$')
	# shellcheck disable=SC2086
	go test -count=1 -race -shuffle=on $packages
}

run_race_pack() {
	go test -count=1 -race -shuffle=on ./internal/pack
}

run_race_e2e_shard() {
	local shard=$1 total=$2 pattern
	build_pmo
	pattern=$(shard_pattern "$shard" "$total" -race)
	go test -count=1 -race -shuffle=on -run "^(${pattern})$" ./internal/e2e/
}

case "$slice" in
	core)
		[[ $# -le 1 ]] || usage
		suite=$(parse_suite "${1:-full}")
		TIMEFORMAT="ci-check: core ($suite) %3R s"
		time run_core "$suite"
		;;
	e2e-packed)
		[[ $# -le 2 ]] || usage
		if [[ ${1:-} == */* ]]; then
			parse_shard "$1"
			suite=$(parse_suite "${2:-full}")
			TIMEFORMAT="ci-check: e2e-packed $shard/$total ($suite) %3R s"
			time run_e2e_packed "$suite" "$shard" "$total"
		else
			[[ $# -le 1 ]] || usage
			suite=$(parse_suite "${1:-full}")
			TIMEFORMAT="ci-check: e2e-packed ($suite) %3R s"
			time run_e2e_packed "$suite"
		fi
		;;
	e2e)
		[[ $# -ge 1 && $# -le 2 ]] || usage
		parse_shard "$1"
		suite=$(parse_suite "${2:-full}")
		TIMEFORMAT="ci-check: e2e $shard/$total ($suite) %3R s"
		time run_e2e_shard "$shard" "$total" "$suite"
		;;
	race-core)
		[[ $# -eq 0 ]] || usage
		TIMEFORMAT='ci-check: race-core %3R s'
		time run_race_core
		;;
	race-pack)
		[[ $# -eq 0 ]] || usage
		TIMEFORMAT='ci-check: race-pack %3R s'
		time run_race_pack
		;;
	race-e2e)
		[[ $# -eq 1 ]] || usage
		parse_shard "$1"
		TIMEFORMAT="ci-check: race-e2e $shard/$total %3R s"
		time run_race_e2e_shard "$shard" "$total"
		;;
	*) usage ;;
esac
