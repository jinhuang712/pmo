#!/bin/sh
# Builds what a release of pmo holds, into dist/: one archive for each system pmo runs on, and their checksums.
#
#   scripts/build-release.sh <version>      such as 0.2.0, without a v
#
# The release workflow runs it for a tag, and the test of install.sh runs it too, so that the install is tried on
# the same files a release has. pmo is pure Go, so one machine builds for all four systems.
set -eu

version=${1:?usage: scripts/build-release.sh <version>}
root=$(cd "$(dirname "$0")/.." && pwd)
dist=${PMO_DIST:-$root/dist}

rm -rf "$dist"
mkdir -p "$dist"
# An archive carries the licence of pmo and the one of the library that is built into the program, which asks for it.
library=$(cd "$root" && go list -m -f '{{.Dir}}' github.com/klauspost/compress)
pids=""
for target in darwin/arm64 darwin/amd64 linux/arm64 linux/amd64; do
	(
		os=${target%/*}
		arch=${target#*/}
		stage="$dist/stage_${os}_${arch}"
		rm -rf "$stage"
		mkdir -p "$stage"
		(cd "$root" && CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
			-ldflags "-s -w -X github.com/jinhuang712/pmo/internal/cli.Version=$version -X github.com/jinhuang712/pmo/internal/cli.build=release" -o "$stage/pmo" ./cmd/pmo)
		cp "$root/LICENSE" "$stage/LICENSE"
		cp "$library/LICENSE" "$stage/LICENSE-klauspost-compress"
		tar -czf "$dist/pmo_${os}_${arch}.tar.gz" -C "$stage" pmo LICENSE LICENSE-klauspost-compress
		rm -rf "$stage"
	) &
	pids="$pids $!"
done
for pid in $pids; do
	wait "$pid"
done
rm -rf "$dist"/stage_*
(cd "$dist" && shasum -a 256 pmo_*.tar.gz >checksums.txt)
ls -l "$dist"
