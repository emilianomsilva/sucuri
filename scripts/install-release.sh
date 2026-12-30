#!/usr/bin/env bash
# Install a Sucuri GitHub release for the current user (Linux x86_64).
# Usage:
#   curl -fsSL https://github.com/emilianomsilva/sucuri/releases/latest/download/install.sh | bash
#   SUCURI_VERSION=v0.1.0 bash scripts/install-release.sh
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
  echo "Downloading Sucuri (${VERSION})..."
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
ICON_SIZES="16 24 32 48 64 128 256 512 1024"

mkdir -p "$LIB_DIR/assets" "$LIB_DIR/fonts" "$BIN_DIR" "$APPLICATIONS_DIR" "$DATA_HOME/icons" "$PIXMAPS_DIR"

copy_atomic() {
  local ca_src="$1"
  local ca_dst="$2"
  local ca_tmp="${ca_dst}.new.$$"
  cp "$ca_src" "$ca_tmp"
  chmod 755 "$ca_tmp"
  mv -f "$ca_tmp" "$ca_dst"
}

copy_atomic "$SRC/sucuri" "$LIB_DIR/sucuri"
if [[ -d "$SRC/assets" ]]; then
  cp -a "$SRC/assets/." "$LIB_DIR/assets/"
fi
if [[ -d "$SRC/fonts" ]]; then
  cp -a "$SRC/fonts/." "$LIB_DIR/fonts/"
fi

cat > "$BIN_DIR/sucuri" <<'LAUNCH'
#!/usr/bin/env bash
# Sucuri File Manager launcher
# Prefer X11/XWayland on Linux desktops so the window gets native OS titlebar,
# resize borders, multi-monitor dragging, and dynamic X11 edge/corner tiling.
# Override with SUCURI_DISPLAY=wayland if pure Wayland is desired.
if [[ -n "${DISPLAY:-}" && "${SUCURI_DISPLAY:-x11}" == "x11" ]]; then
  unset WAYLAND_DISPLAY
fi
export SUCURI_ASSETS_DIR="${SUCURI_ASSETS_DIR:-${HOME}/.local/lib/sucuri/assets}"
export SUCURI_FONTS_DIR="${SUCURI_FONTS_DIR:-${HOME}/.local/lib/sucuri/fonts}"
exec "${HOME}/.local/lib/sucuri/sucuri" "$@"
LAUNCH
chmod 755 "$BIN_DIR/sucuri"

ABS_ICON="$HICOLOR_DIR/256x256/apps/sucuri.png"
cat > "$APPLICATIONS_DIR/sucuri.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Version=1.0
Name=Sucuri
GenericName=File Manager
Comment=Fast native multi-pane file navigator
Exec=$BIN_DIR/sucuri %F
TryExec=$BIN_DIR/sucuri
Icon=$ABS_ICON
Terminal=false
Categories=System;FileTools;FileManager;
MimeType=inode/directory;
Keywords=file;manager;explorer;files;
StartupNotify=true
StartupWMClass=sucuri
DESKTOP

install_icons() {
  local ii_root="$1"
  local ii_base="$SRC/assets"
  for ii_size in $ICON_SIZES; do
    local ii_dir="$ii_root/${ii_size}x${ii_size}/apps"
    mkdir -p "$ii_dir"
    for ii_name in sucuri sucuri-light sucuri-dark; do
      local ii_src
      if [[ "$ii_name" == "sucuri-dark" ]]; then
        ii_src="$ii_base/icons/sucuri-dark-${ii_size}.png"
      else
        ii_src="$ii_base/icons/sucuri-light-${ii_size}.png"
      fi
      if [[ -f "$ii_src" ]]; then
        cp -f "$ii_src" "$ii_dir/${ii_name}.png"
      fi
    done
  done
  local ii_sdir="$ii_root/scalable/apps"
  mkdir -p "$ii_sdir"
  [[ -f "$ii_base/sucuri_light.svg" ]] && cp -f "$ii_base/sucuri_light.svg" "$ii_sdir/sucuri.svg"
  [[ -f "$ii_base/sucuri_light.svg" ]] && cp -f "$ii_base/sucuri_light.svg" "$ii_sdir/sucuri-light.svg"
  [[ -f "$ii_base/sucuri_dark.svg" ]] && cp -f "$ii_base/sucuri_dark.svg" "$ii_sdir/sucuri-dark.svg"
}

install_icons "$HICOLOR_DIR"
if [[ "$ALT_HICOLOR_DIR" != "$HICOLOR_DIR" ]]; then
  install_icons "$ALT_HICOLOR_DIR"
fi
if [[ -f "$SRC/assets/icons/sucuri-light-256.png" ]]; then
  cp -f "$SRC/assets/icons/sucuri-light-256.png" "$PIXMAPS_DIR/sucuri.png"
  cp -f "$SRC/assets/icons/sucuri-light-256.png" "$DATA_HOME/icons/sucuri.png"
fi

command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -f -t "$HICOLOR_DIR" >/dev/null 2>&1 || true
command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$APPLICATIONS_DIR" >/dev/null 2>&1 || true

echo "Installed Sucuri to $LIB_DIR (launcher: $BIN_DIR/sucuri)"
case ":${PATH}:" in
  *":${BIN_DIR}:"*) ;;
  *) echo "Note: add ${BIN_DIR} to your PATH to run 'sucuri' from any terminal." ;;
esac
