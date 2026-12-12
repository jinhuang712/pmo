#!/bin/bash
# Runs the seven checks of AGENTS.md and the race run, one by one and from a cleared test cache, in the current
# checkout. It stops at the first that fails and says which. scripts/release.sh runs it in a clone at the tag.
set -uo pipefail

step() {
	echo "check: $*"
	if ! "$@"; then
		echo "check failed: $*" >&2
		exit 1
	fi
}

go clean -testcache
start=$(date +%s)
step go build -o bin/pmo ./cmd/pmo
step go test ./...
step env PMO_E2E_PACKED=1 go test ./internal/e2e/
step go vet ./...
echo "check: the first four took $(($(date +%s) - start)) s at a load of $(uptime | sed 's/.*load averages*: //')"
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "check failed: gofmt -l . lists $unformatted" >&2
	exit 1
fi
step bin/pmo check
step bin/pmo render --check
step go test -race -shuffle=on ./...
echo "check: all passed"
