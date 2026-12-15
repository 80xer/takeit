#!/bin/sh
# Install takeit on macOS:
#   curl -fsSL https://raw.githubusercontent.com/80xer/takeit/main/install.sh | sh
# TAKEIT_VERSION=v0.1.0 pins a release. TAKEIT_INSTALL_DIR changes the target folder.
set -eu

REPO="80xer/takeit"
DIR="${TAKEIT_INSTALL_DIR:-$HOME/.local/bin}"

[ "$(uname -s)" = "Darwin" ] || { echo "takeit: macOS only for now" >&2; exit 1; }
case "$(uname -m)" in
  arm64) ARCH=arm64 ;;
  x86_64) ARCH=amd64 ;;
  *) echo "takeit: unsupported CPU $(uname -m)" >&2; exit 1 ;;
esac

if [ -n "${TAKEIT_VERSION:-}" ]; then
  BASE="https://github.com/$REPO/releases/download/$TAKEIT_VERSION"
else
  BASE="https://github.com/$REPO/releases/latest/download"
fi
FILE="takeit-darwin-$ARCH"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
curl -fsSL "$BASE/$FILE" -o "$TMP/$FILE"
curl -fsSL "$BASE/checksums.txt" -o "$TMP/checksums.txt"

WANT="$(awk -v f="$FILE" '$2 == f { print $1 }' "$TMP/checksums.txt")"
GOT="$(shasum -a 256 "$TMP/$FILE" | awk '{ print $1 }')"
if [ -z "$WANT" ] || [ "$WANT" != "$GOT" ]; then
  echo "takeit: checksum mismatch, nothing installed" >&2
  exit 1
fi

mkdir -p "$DIR"
# Copy next to the target, then rename: a running takeit is never half-overwritten.
cp "$TMP/$FILE" "$DIR/.takeit.new"
chmod 755 "$DIR/.takeit.new"
mv "$DIR/.takeit.new" "$DIR/takeit"

echo "Installed takeit $("$DIR/takeit" version) at $DIR/takeit"
case ":$PATH:" in
  *":$DIR:"*) ;;
  *) echo "Add it to your PATH: echo 'export PATH=\"$DIR:\$PATH\"' >> ~/.zshrc && exec zsh" ;;
esac
echo "Next: run 'takeit setup' for the Codex skill, then 'takeit codex' where Claude Code stopped."
