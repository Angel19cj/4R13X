#!/bin/sh
# ARTEX one-line installer (plan item #13).
#
#   curl -fsSL https://raw.githubusercontent.com/BaaRai/ARTEX/main/scripts/get-artex.sh | sh
#
# It downloads the release archive for this OS/arch, verifies it against the
# release's SHA256SUMS, unpacks it under an install dir, and puts `artex` on
# PATH. It installs files only — the ARTEX server still needs PostgreSQL and the
# sandbox runner (see docs/ and run.sh); this just lays down the binary + skills
# + wordlists so `artex` is runnable.
#
# Environment overrides:
#   ARTEX_REPO         owner/name of the GitHub repo   (default BaaRai/ARTEX)
#   ARTEX_VERSION      release tag, e.g. v1.2.3         (default: latest)
#   ARTEX_INSTALL_DIR  where releases are unpacked      (default ~/.artex)
#   ARTEX_BIN_DIR      where the `artex` symlink goes   (default ~/.local/bin)
set -eu

REPO="${ARTEX_REPO:-BaaRai/ARTEX}"
VERSION="${ARTEX_VERSION:-latest}"
INSTALL_DIR="${ARTEX_INSTALL_DIR:-$HOME/.artex}"
BIN_DIR="${ARTEX_BIN_DIR:-$HOME/.local/bin}"

say()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33mwarning:\033[0m %s\n' "$*" >&2; }
die()  { printf '\033[1;31merror:\033[0m %s\n' "$*" >&2; exit 1; }

need() { command -v "$1" >/dev/null 2>&1 || die "this installer needs '$1' on PATH"; }
need uname
need unzip
# a downloader
if command -v curl >/dev/null 2>&1; then DL="curl -fsSL -o"; DLO="curl -fsSL";
elif command -v wget >/dev/null 2>&1; then DL="wget -qO"; DLO="wget -qO-";
else die "this installer needs 'curl' or 'wget'"; fi
# a checksum tool
if command -v sha256sum >/dev/null 2>&1; then SHA() { sha256sum "$1" | cut -d' ' -f1; };
elif command -v shasum >/dev/null 2>&1; then SHA() { shasum -a 256 "$1" | cut -d' ' -f1; };
else die "this installer needs 'sha256sum' or 'shasum'"; fi

# --- detect platform -------------------------------------------------------
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux)  GOOS=linux ;;
  darwin) GOOS=darwin ;;
  *) die "unsupported OS '$os' — on Windows download the .zip from the releases page" ;;
esac
arch=$(uname -m)
case "$arch" in
  x86_64|amd64)  GOARCH=amd64 ;;
  aarch64|arm64) GOARCH=arm64 ;;
  *) die "unsupported architecture '$arch' (amd64 and arm64 are published)" ;;
esac
say "platform: ${GOOS}/${GOARCH}"

# --- resolve version -------------------------------------------------------
if [ "$VERSION" = latest ]; then
  say "resolving the latest release of $REPO"
  # The releases/latest page redirects to /tag/<version>; read the tag from it
  # without needing a GitHub token or jq.
  VERSION=$($DLO "https://github.com/$REPO/releases/latest" 2>/dev/null \
    | sed -n 's#.*/releases/tag/\([^"<]*\).*#\1#p' | head -n1)
  [ -n "$VERSION" ] || die "could not resolve the latest version; set ARTEX_VERSION=vX.Y.Z"
fi
say "version: $VERSION"

asset="artex-${VERSION}-${GOOS}-${GOARCH}.zip"
base="https://github.com/$REPO/releases/download/$VERSION"

# --- download + verify -----------------------------------------------------
tmp=$(mktemp -d "${TMPDIR:-/tmp}/artex-install.XXXXXX") || die "mktemp failed"
trap 'rm -rf "$tmp"' EXIT INT TERM

say "downloading $asset"
$DL "$tmp/$asset" "$base/$asset" || die "download failed: $base/$asset"
say "downloading SHA256SUMS"
$DL "$tmp/SHA256SUMS" "$base/SHA256SUMS" || die "download failed: $base/SHA256SUMS"

want=$(grep " $asset\$" "$tmp/SHA256SUMS" | cut -d' ' -f1 || true)
[ -n "$want" ] || die "SHA256SUMS has no entry for $asset"
got=$(SHA "$tmp/$asset")
[ "$want" = "$got" ] || die "checksum mismatch for $asset
  expected $want
  got      $got"
say "checksum OK"

# --- install ---------------------------------------------------------------
dest="$INSTALL_DIR/$VERSION"
say "installing into $dest"
rm -rf "$dest"
mkdir -p "$INSTALL_DIR"
unzip -q "$tmp/$asset" -d "$tmp/unpack"
# the zip holds one top dir artex-<version>-<os>-<arch>/
inner="$tmp/unpack/artex-${VERSION}-${GOOS}-${GOARCH}"
[ -d "$inner" ] || inner=$(find "$tmp/unpack" -mindepth 1 -maxdepth 1 -type d | head -n1)
[ -d "$inner" ] || die "unexpected archive layout"
mv "$inner" "$dest"
[ -f "$dest/artex" ] || die "archive did not contain the artex binary"
chmod +x "$dest/artex" "$dest/start.sh" 2>/dev/null || true
ln -sfn "$dest" "$INSTALL_DIR/current"

mkdir -p "$BIN_DIR"
ln -sfn "$INSTALL_DIR/current/artex" "$BIN_DIR/artex"
say "linked $BIN_DIR/artex -> $INSTALL_DIR/current/artex"

# --- post-install guidance -------------------------------------------------
printf '\n'
say "ARTEX $VERSION installed."
case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *) warn "$BIN_DIR is not on your PATH — add it, e.g.:
      export PATH=\"$BIN_DIR:\$PATH\"" ;;
esac
cat <<EOF

Next:
  - ARTEX needs PostgreSQL and the sandbox runner to actually run tasks.
    The simplest path is the Docker stack: see run.sh and docs/ in the repo.
  - Verify the binary:   artex -h
  - The official entry point is start.sh (guardian/relauncher):
      $INSTALL_DIR/current/start.sh
EOF
