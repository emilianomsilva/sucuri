#!/usr/bin/env bash
# Install a Sucuri GitHub release for the current user (Linux x86_64).
# Usage:
#   curl -fsSL https://github.com/emilianomsilva/sucuri/releases/latest/download/install.sh | sh
#   SUCURI_VERSION=v0.1.0 sh scripts/install-release.sh
set -euo pipefail

VERSION="${SUCURI_VERSION:-latest}"
if [[ "$VERSION" == "latest" ]]; then
  BASE="https://github.com/emilianomsilva/sucuri/releases/latest/download"
else
  BASE="https://github.com/emilianomsilva/sucuri/releases/download/${VERSION}"
fi

case "$(uname -s)" in
  Linux) ;;
  *) echo "error: this installer supports Linux only" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) ;;
  *) echo "error: this installer supports x86_64 only" >&2; exit 1 ;;
esac

TMP="$(mktemp -d "${TMPDIR:-/tmp}/sucuri-install.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT
ARCHIVE="$TMP/sucuri-linux-x86_64.tar.gz"

if [[ -n "${SUCURI_TARBALL:-}" ]]; then
  cp "$SUCURI_TARBALL" "$ARCHIVE"
else
  curl -fsSL "$BASE/sucuri-linux-x86_64.tar.gz" -o "$ARCHIVE"
  if curl -fsSL "$BASE/SHA256SUMS" -o "$TMP/SHA256SUMS" 2>/dev/null; then
    (cd "$TMP" && grep ' sucuri-linux-x86_64.tar.gz$' SHA256SUMS | sha256sum -c -)
  fi
fi
mkdir -p "$TMP/unpack"
tar -xzf "$ARCHIVE" -C "$TMP/unpack"
SRC="$TMP/unpack"

LIB_DIR="${HOME}/.local/lib/sucuri"
BIN_DIR="${HOME}/.local/bin"
DATA_HOME="${XDG_DATA_HOME:-$HOME/.local/share}"
APPLICATIONS_DIR="$DATA_HOME/applications"
HICOLOR_DIR="$DATA_HOME/icons/hicolor"
ALT_HICOLOR_DIR="$HOME/.icons/hicolor"
PIXMAPS_DIR="$DATA_HOME/pixmaps"
ALT_PIXMAPS_DIR="$HOME/.local/share/pixmaps"
ICON_SIZES=(16 24 32 48 64 128 256 512 1024)

mkdir -p "$LIB_DIR/assets" "$LIB_DIR/lib" "$BIN_DIR" "$APPLICATIONS_DIR" "$DATA_HOME/icons" "$DATA_HOME/pixmaps"
copy_atomic() {
  local src="$1" dst="$2"
  local tmp="${dst}.new.$$"
  cp "$src" "$tmp"
  chmod --reference="$src" "$tmp" 2>/dev/null || chmod 755 "$tmp"
  mv -f "$tmp" "$dst"
}
copy_atomic "$SRC/sucuri" "$LIB_DIR/sucuri"
[[ -x "$SRC/sucuri-bridge" ]] && copy_atomic "$SRC/sucuri-bridge" "$LIB_DIR/sucuri-bridge"
cp -a "$SRC/assets/." "$LIB_DIR/assets/"
if [[ -d "$SRC/lib" ]]; then
  cp -a "$SRC/lib/." "$LIB_DIR/lib/"
fi

cat > "$BIN_DIR/sucuri" <<LAUNCH
#!/bin/sh
# Sucuri launcher installed from a release archive.
export SUCURI_ASSETS_DIR="\${SUCURI_ASSETS_DIR:-\${HOME}/.local/lib/sucuri/assets}"
export LD_LIBRARY_PATH="\${HOME}/.local/lib/sucuri/lib\${LD_LIBRARY_PATH:+:\${LD_LIBRARY_PATH}}"
exec "\${HOME}/.local/lib/sucuri/sucuri" "\$@"
LAUNCH
chmod +x "$BIN_DIR/sucuri"

cat > "$APPLICATIONS_DIR/sucuri.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Version=1.0
Name=Sucuri
GenericName=File Manager
Comment=Multi-pane file navigator
Exec=$BIN_DIR/sucuri %F
TryExec=$BIN_DIR/sucuri
Icon=sucuri
Terminal=false
Categories=System;FileTools;FileManager;
MimeType=inode/directory;
Keywords=file;manager;explorer;files;
StartupNotify=true
StartupWMClass=sucuri
DESKTOP

install_icons() {
  local root="$1" size dir name src base="$SRC/assets"
  for size in "${ICON_SIZES[@]}"; do
    dir="$root/${size}x${size}/apps"
    mkdir -p "$dir"
    for name in sucuri sucuri-light sucuri-dark; do
      if [[ "$name" == "sucuri-dark" ]]; then
        src="$base/icons/sucuri-dark-${size}.png"
      else
        src="$base/icons/sucuri-light-${size}.png"
      fi
      [[ -f "$src" ]] && cp -f "$src" "$dir/${name}.png"
    done
  done
  dir="$root/scalable/apps"
  mkdir -p "$dir"
  [[ -f "$base/sucuri_light.svg" ]] && cp -f "$base/sucuri_light.svg" "$dir/sucuri.svg"
  [[ -f "$base/sucuri_light.svg" ]] && cp -f "$base/sucuri_light.svg" "$dir/sucuri-light.svg"
  [[ -f "$base/sucuri_dark.svg" ]] && cp -f "$base/sucuri_dark.svg" "$dir/sucuri-dark.svg"
}
install_icons "$HICOLOR_DIR"
[[ "$ALT_HICOLOR_DIR" != "$HICOLOR_DIR" ]] && install_icons "$ALT_HICOLOR_DIR"
for dir in "$PIXMAPS_DIR" "$ALT_PIXMAPS_DIR"; do
  mkdir -p "$dir"
  [[ -f "$SRC/assets/icons/sucuri-light-256.png" ]] && cp -f "$SRC/assets/icons/sucuri-light-256.png" "$dir/sucuri.png"
  [[ -f "$SRC/assets/icons/sucuri-light-256.png" ]] && cp -f "$SRC/assets/icons/sucuri-light-256.png" "$dir/sucuri-light.png"
  [[ -f "$SRC/assets/icons/sucuri-dark-256.png" ]] && cp -f "$SRC/assets/icons/sucuri-dark-256.png" "$dir/sucuri-dark.png"
done
[[ -f "$SRC/assets/icons/sucuri-light-256.png" ]] && cp -f "$SRC/assets/icons/sucuri-light-256.png" "$DATA_HOME/icons/sucuri.png"
command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -f -t "$HICOLOR_DIR" >/dev/null 2>&1 || true
command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$APPLICATIONS_DIR" >/dev/null 2>&1 || true
command -v kbuildsycoca6 >/dev/null 2>&1 && kbuildsycoca6 --noincremental >/dev/null 2>&1 || true

echo "installed Sucuri to $LIB_DIR (launcher: $BIN_DIR/sucuri)"
