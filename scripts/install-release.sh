#!/bin/sh
# Install a Sucuri GitHub release for the current user (Linux x86_64).
# Usage:
#   curl -fsSL https://github.com/emilianomsilva/sucuri/releases/latest/download/install.sh | sh
#   SUCURI_VERSION=v0.1.2 sh scripts/install-release.sh
set -eu

VERSION="${SUCURI_VERSION:-latest}"
if [ "$VERSION" = "latest" ]; then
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

if [ -n "${SUCURI_TARBALL:-}" ]; then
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
ICON_SIZES="16 24 32 48 64 128 256 512 1024"

mkdir -p "$LIB_DIR/assets" "$LIB_DIR/lib" "$BIN_DIR" "$APPLICATIONS_DIR" "$DATA_HOME/icons" "$DATA_HOME/pixmaps"
copy_atomic() {
  ca_src="$1"
  ca_dst="$2"
  ca_tmp="${ca_dst}.new.$$"
  cp "$ca_src" "$ca_tmp"
  chmod --reference="$ca_src" "$ca_tmp" 2>/dev/null || chmod 755 "$ca_tmp"
  mv -f "$ca_tmp" "$ca_dst"
}
copy_atomic "$SRC/sucuri" "$LIB_DIR/sucuri"
if [ -x "$SRC/sucuri-bridge" ]; then
  copy_atomic "$SRC/sucuri-bridge" "$LIB_DIR/sucuri-bridge"
fi
cp -a "$SRC/assets/." "$LIB_DIR/assets/"
if [ -d "$SRC/lib" ]; then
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
  ii_root="$1"
  ii_base="$SRC/assets"
  for ii_size in $ICON_SIZES; do
    ii_dir="$ii_root/${ii_size}x${ii_size}/apps"
    mkdir -p "$ii_dir"
    for ii_name in sucuri sucuri-light sucuri-dark; do
      if [ "$ii_name" = "sucuri-dark" ]; then
        ii_src="$ii_base/icons/sucuri-dark-${ii_size}.png"
      else
        ii_src="$ii_base/icons/sucuri-light-${ii_size}.png"
      fi
      if [ -f "$ii_src" ]; then
        cp -f "$ii_src" "$ii_dir/${ii_name}.png"
      fi
    done
  done
  ii_dir="$ii_root/scalable/apps"
  mkdir -p "$ii_dir"
  [ -f "$ii_base/sucuri_light.svg" ] && cp -f "$ii_base/sucuri_light.svg" "$ii_dir/sucuri.svg"
  [ -f "$ii_base/sucuri_light.svg" ] && cp -f "$ii_base/sucuri_light.svg" "$ii_dir/sucuri-light.svg"
  [ -f "$ii_base/sucuri_dark.svg" ] && cp -f "$ii_base/sucuri_dark.svg" "$ii_dir/sucuri-dark.svg"
}
install_icons "$HICOLOR_DIR"
if [ "$ALT_HICOLOR_DIR" != "$HICOLOR_DIR" ]; then
  install_icons "$ALT_HICOLOR_DIR"
fi
for pm_dir in "$PIXMAPS_DIR" "$ALT_PIXMAPS_DIR"; do
  mkdir -p "$pm_dir"
  [ -f "$SRC/assets/icons/sucuri-light-256.png" ] && cp -f "$SRC/assets/icons/sucuri-light-256.png" "$pm_dir/sucuri.png"
  [ -f "$SRC/assets/icons/sucuri-light-256.png" ] && cp -f "$SRC/assets/icons/sucuri-light-256.png" "$pm_dir/sucuri-light.png"
  [ -f "$SRC/assets/icons/sucuri-dark-256.png" ] && cp -f "$SRC/assets/icons/sucuri-dark-256.png" "$pm_dir/sucuri-dark.png"
done
[ -f "$SRC/assets/icons/sucuri-light-256.png" ] && cp -f "$SRC/assets/icons/sucuri-light-256.png" "$DATA_HOME/icons/sucuri.png"
command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -f -t "$HICOLOR_DIR" >/dev/null 2>&1 || true
command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$APPLICATIONS_DIR" >/dev/null 2>&1 || true
command -v kbuildsycoca6 >/dev/null 2>&1 && kbuildsycoca6 --noincremental >/dev/null 2>&1 || true

echo "installed Sucuri to $LIB_DIR (launcher: $BIN_DIR/sucuri)"
