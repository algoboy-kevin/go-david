#!/bin/sh
# Install or update david from a GitHub release.
#
#   sh scripts/install.sh                  # latest release
#   sh scripts/install.sh --version 1.0.0  # a pinned release
#   sh scripts/install.sh --dest ~/bin     # where to put the binary
#
# It downloads the archive for this OS and architecture, verifies it against
# the release's checksums.txt, and installs the binary. Re-running it is the
# update command: it replaces whatever version is in DEST.
#
# david itself never updates anything: it has no network access at runtime, so
# the update is always this script (or `go install`).
set -eu

REPO=algoboy-kevin/go-david
VERSION=""
DEST=""
BIN=david

usage() {
	sed -n '2,8p' "$0" | sed 's/^# \{0,1\}//'
	exit 0
}

while [ $# -gt 0 ]; do
	case "$1" in
	--version) VERSION=${2:?--version needs a value such as 1.0.0}; shift 2 ;;
	--dest) DEST=${2:?--dest needs a directory}; shift 2 ;;
	-h|--help) usage ;;
	*) echo "install.sh: unknown argument $1" >&2; usage ;;
	esac
done

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
darwin|linux) ;;
*) echo "install.sh: no release archive for $os (darwin and linux only)" >&2; exit 2 ;;
esac

arch=$(uname -m)
case "$arch" in
x86_64|amd64) arch=amd64 ;;
aarch64|arm64) arch=arm64 ;;
*) echo "install.sh: no release archive for $arch (arm64 and amd64 only)" >&2; exit 2 ;;
esac

if [ -z "$VERSION" ]; then
	# The API answers without authentication for a public repository; a rate
	# limit is reported rather than hidden, because a silent fallback to an old
	# version would be worse than a clear failure.
	VERSION=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" |
		sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -n 1)
	[ -n "$VERSION" ] || { echo "install.sh: cannot read the latest release from the GitHub API; pass --version" >&2; exit 2; }
fi

if [ -z "$DEST" ]; then
	for d in /usr/local/bin "$HOME/.local/bin" /opt/homebrew/bin "$HOME/bin"; do
		if [ -d "$d" ] && [ -w "$d" ]; then DEST=$d; break; fi
	done
fi
[ -n "$DEST" ] || { echo "install.sh: no writable directory on PATH found; pass --dest" >&2; exit 2; }
mkdir -p "$DEST"

base="https://github.com/$REPO/releases/download/v$VERSION"
file="${BIN}_${VERSION}_${os}_${arch}.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "downloading $file"
curl -fsSL -o "$tmp/$file" "$base/$file"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt"

want=$(sed -n "s/^\([0-9a-f]\{64\}\)  ${file}\$/\1/p" "$tmp/checksums.txt")
[ -n "$want" ] || { echo "install.sh: checksums.txt has no entry for $file" >&2; exit 2; }
if command -v sha256sum >/dev/null 2>&1; then
	got=$(sha256sum "$tmp/$file" | cut -d' ' -f1)
else
	got=$(shasum -a 256 "$tmp/$file" | cut -d' ' -f1)
fi
if [ "$got" != "$want" ]; then
	echo "install.sh: checksum mismatch for $file" >&2
	echo "  want $want" >&2
	echo "  got  $got" >&2
	exit 2
fi

tar -xzf "$tmp/$file" -C "$tmp" "$BIN"
install -m 0755 "$tmp/$BIN" "$DEST/$BIN"

echo "installed $DEST/$BIN"
"$DEST/$BIN" version
case ":$PATH:" in
*":$DEST:"*) ;;
*) echo "note: $DEST is not on PATH; add it to your shell profile" ;;
esac
