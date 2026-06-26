#!/bin/sh
# install.sh — download and install the flick binary from GitHub Releases.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/evgfitil/flick/main/install.sh | sh
#
# Environment:
#   PREFIX   install directory          (default: $HOME/.local/bin)
#   VERSION  release tag to install     (default: latest, e.g. v0.1.0)
#
# The script detects OS/arch, downloads the matching GoReleaser archive plus
# checksums.txt, verifies the SHA-256, and installs the `flick` binary. It fails
# loudly on any error. macOS users are encouraged to use Homebrew instead
# (`brew install evgfitil/tap/flick`); this script targets Linux.

set -eu

REPO="evgfitil/flick"
PREFIX="${PREFIX:-$HOME/.local/bin}"

# fail prints a message to stderr and exits non-zero.
fail() {
	printf 'install.sh: error: %s\n' "$1" >&2
	exit 1
}

# need checks that a required command is available on PATH.
need() {
	command -v "$1" >/dev/null 2>&1 || fail "required command not found: $1"
}

need uname
need tar
need mkdir
need install
need mktemp
need sed
need awk
need head

# A downloader: prefer curl, fall back to wget.
if command -v curl >/dev/null 2>&1; then
	download() { curl -fsSL "$1" -o "$2"; }
	download_stdout() { curl -fsSL "$1"; }
elif command -v wget >/dev/null 2>&1; then
	download() { wget -qO "$2" "$1"; }
	download_stdout() { wget -qO- "$1"; }
else
	fail "need either curl or wget to download releases"
fi

# Detect OS and map to the GoReleaser archive name.
os="$(uname -s)"
case "$os" in
	Linux) os="linux" ;;
	Darwin)
		os="darwin"
		# shellcheck disable=SC2016  # backtick text is literal guidance, not a command
		printf 'install.sh: note: on macOS, prefer `brew install evgfitil/tap/flick`.\n' >&2
		;;
	*) fail "unsupported OS: $os" ;;
esac

# Detect architecture and map to the GoReleaser archive name.
arch="$(uname -m)"
case "$arch" in
	x86_64 | amd64) arch="amd64" ;;
	aarch64 | arm64) arch="arm64" ;;
	*) fail "unsupported architecture: $arch" ;;
esac

# Resolve the release tag (latest unless VERSION is pinned).
tag="${VERSION:-}"
if [ -z "$tag" ]; then
	api="https://api.github.com/repos/${REPO}/releases/latest"
	tag="$(download_stdout "$api" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)"
	[ -n "$tag" ] || fail "could not resolve the latest release tag from GitHub (set VERSION=vX.Y.Z to pin a release)"
fi

# Validate the tag is a SemVer release before interpolating it into download
# URLs, so a malformed VERSION fails clearly instead of as an opaque 404.
case "$tag" in
	v[0-9]*.[0-9]*.[0-9]* | [0-9]*.[0-9]*.[0-9]*) ;;
	*) fail "unexpected release tag: ${tag} (expected vX.Y.Z)" ;;
esac

# Normalize to the v-prefixed form GitHub uses for tags. A pinned VERSION may be
# given unprefixed (e.g. 1.2.3); the download URLs interpolate ${tag}, which must
# match the actual tag or every download 404s.
case "$tag" in
	v*) ;;
	*) tag="v${tag}" ;;
esac

# GoReleaser strips the leading `v` from the tag for the archive name.
version="${tag#v}"
archive="flick_${version}_${os}_${arch}.tar.gz"
base="https://github.com/${REPO}/releases/download/${tag}"

# Work in a temp dir that is always cleaned up.
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

printf 'install.sh: downloading %s (%s)...\n' "$archive" "$tag" >&2
download "${base}/${archive}" "${tmp}/${archive}" ||
	fail "failed to download ${base}/${archive}"
download "${base}/checksums.txt" "${tmp}/checksums.txt" ||
	fail "failed to download ${base}/checksums.txt"

# Verify the SHA-256 against checksums.txt (format: "<sha256>  <filename>").
expected="$(awk -v f="$archive" '$2 == f { print $1 }' "${tmp}/checksums.txt" | head -n1)"
[ -n "$expected" ] || fail "no checksum entry for ${archive} in checksums.txt"

if command -v sha256sum >/dev/null 2>&1; then
	actual="$(sha256sum "${tmp}/${archive}" | awk '{ print $1 }')"
elif command -v shasum >/dev/null 2>&1; then
	actual="$(shasum -a 256 "${tmp}/${archive}" | awk '{ print $1 }')"
else
	fail "need sha256sum or shasum to verify the download"
fi

[ "$actual" = "$expected" ] ||
	fail "checksum mismatch for ${archive}: expected ${expected}, got ${actual}"

# Unpack and install the binary.
tar -xzf "${tmp}/${archive}" -C "$tmp" flick ||
	fail "failed to extract flick from ${archive}"

mkdir -p "$PREFIX" || fail "could not create install dir: $PREFIX"
install -m 0755 "${tmp}/flick" "${PREFIX}/flick" ||
	fail "could not install flick to ${PREFIX}"

printf 'install.sh: installed flick %s to %s/flick\n' "$tag" "$PREFIX" >&2

# Warn if the install dir is not on PATH.
case ":${PATH}:" in
	*":${PREFIX}:"*) ;;
	*)
		printf 'install.sh: note: %s is not on your PATH.\n' "$PREFIX" >&2
		# shellcheck disable=SC2016  # $PATH must stay literal in the printed export line
		printf '  add this to your shell profile:\n    export PATH="%s:$PATH"\n' "$PREFIX" >&2
		;;
esac

printf 'install.sh: next, wire flick into Claude Code:\n    %s/flick install\n' "$PREFIX" >&2
