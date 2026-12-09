#!/bin/sh
# Installs pmo: one program, with nothing else to install.
#
#   curl -fsSL https://raw.githubusercontent.com/jinhuang712/pmo/main/install.sh | sh
#
# It takes the newest release for this system, checks the archive against the checksums of the release, and puts
# `pmo` in ~/.local/bin. Three variables change that:
#
#   PMO_VERSION      a release to take in place of the newest, such as 0.2.0
#   PMO_INSTALL_DIR  the folder to put pmo in
#   PMO_RELEASES     where the releases are, in place of GitHub: a URL that holds <version>/<file>
set -eu

repo=https://github.com/jinhuang712/pmo
dir=${PMO_INSTALL_DIR:-$HOME/.local/bin}

fail() {
	echo "install pmo: $1" >&2
	exit 1
}

case $(uname -s) in
Darwin) os=darwin ;;
Linux) os=linux ;;
*) fail "pmo runs on macOS and Linux, and this is $(uname -s)" ;;
esac
case $(uname -m) in
arm64 | aarch64) arch=arm64 ;;
x86_64 | amd64) arch=amd64 ;;
*) fail "pmo is built for arm64 and amd64, and this is $(uname -m)" ;;
esac
command -v curl >/dev/null || fail "curl is needed to download pmo"
command -v tar >/dev/null || fail "tar is needed to unpack pmo"

version=${PMO_VERSION:-}
version=${version#v}
if [ -n "${PMO_RELEASES:-}" ]; then
	[ -n "$version" ] || fail "PMO_RELEASES needs PMO_VERSION, since only GitHub says which release is the newest"
	base=$PMO_RELEASES/$version
elif [ -n "$version" ]; then
	base=$repo/releases/download/v$version
else
	base=$repo/releases/latest/download
fi

file=pmo_${os}_${arch}.tar.gz
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

curl -fsSL "$base/$file" -o "$tmp/$file" || fail "could not download $base/$file"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" || fail "could not download $base/checksums.txt"

want=$(awk -v f="$file" '$2 == f { print $1 }' "$tmp/checksums.txt")
[ -n "$want" ] || fail "the checksums of the release do not name $file"
if command -v sha256sum >/dev/null; then
	got=$(sha256sum "$tmp/$file" | awk '{ print $1 }')
else
	got=$(shasum -a 256 "$tmp/$file" | awk '{ print $1 }')
fi
[ "$got" = "$want" ] || fail "$file does not match its checksum, so nothing was installed"

tar -xzf "$tmp/$file" -C "$tmp" pmo
mkdir -p "$dir"
# A move in the same folder replaces a pmo that is running without breaking it.
mv "$tmp/pmo" "$dir/.pmo.new"
chmod 755 "$dir/.pmo.new"
mv "$dir/.pmo.new" "$dir/pmo"

echo "installed $("$dir/pmo" version) in $dir"
case ":$PATH:" in
*":$dir:"*) ;;
*) echo "$dir is not on your PATH; add it, or run $dir/pmo" ;;
esac
