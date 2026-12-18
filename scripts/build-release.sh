#!/bin/sh
# Builds what a release of pmo holds, into dist/: one archive for each system pmo runs on, and their checksums.
#
#   scripts/build-release.sh <version>      such as 0.2.0, without a v
#
# The release workflow runs it for a tag, and the test of install.sh runs it too, so that the install is tried on
# the same files a release has. pmo is pure Go, so one machine builds for all four systems.
set -eu

version=${1:?usage: scripts/build-release.sh <version> [reviewed commit]}
revision=${2:-}
root=$(cd "$(dirname "$0")/.." && pwd)
dist=${PMO_DIST:-$root/dist}
export LC_ALL=C

# Normalize tar metadata and omit gzip's name and timestamp. A rerun on
# the same builder must recognize the files it already uploaded.
archive() (
	output=$2
	cd "$1"
	chmod 755 pmo
	chmod 644 LICENSE LICENSE-klauspost-compress
	TZ=UTC0 touch -t 200001010000.00 pmo LICENSE LICENSE-klauspost-compress
	case $(tar --version) in
		*bsdtar*) set -- --uid 0 --gid 0 ;;
		*) set -- --owner=0 --group=0 ;;
	esac
	tar -cf package.tar --format=ustar --numeric-owner "$@" pmo LICENSE LICENSE-klauspost-compress
	gzip -9nc package.tar > "$output"
)

check_build() {
	go version -m "$1" > "$1.info"
	for field in "GOOS=$2" "GOARCH=$3" CGO_ENABLED=0 "vcs.revision=$revision" vcs.modified=false; do
		grep -Fqx "$(printf '\tbuild\t%s' "$field")" "$1.info" || {
			echo "release: $1 lacks $field" >&2
			return 1
		}
	done
}

rm -rf "$dist"
mkdir -p "$dist"
dist=$(cd "$dist" && pwd)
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
		# Limit inlining to keep the distribution under 3 MiB. Leave the
		# standard library and the compression dependency optimized.
		(cd "$root" && CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
			-gcflags='github.com/jinhuang712/pmo/internal/...=-l' \
			-ldflags "-s -w -X github.com/jinhuang712/pmo/internal/cli.Version=$version -X github.com/jinhuang712/pmo/internal/cli.build=release" -o "$stage/pmo" ./cmd/pmo)
		if [ -n "$revision" ]; then
			check_build "$stage/pmo" "$os" "$arch"
		fi
		cp "$root/LICENSE" "$stage/LICENSE"
		cp "$library/LICENSE" "$stage/LICENSE-klauspost-compress"
		archive "$stage" "$dist/pmo_${os}_${arch}.tar.gz"
		rm -rf "$stage"
	) &
	pids="$pids $!"
done
failed=0
for pid in $pids; do
	wait "$pid" || failed=1
done
[ "$failed" = 0 ] || exit 1
rm -rf "$dist"/stage_*
(cd "$dist" && shasum -a 256 pmo_*.tar.gz >checksums.txt)
ls -l "$dist"
