#!/usr/bin/env bash
# Install Sucuri (Qt UI + Go backends + JSON-generated LVGL sidecar) for the
# current user:
#   ~/.local/lib/sucuri-qt/{sucuri,sucuri_ui.so,sucuri_core.so,sucuri-worker,
#                           sucuri-lvgl,sucuri-bridge}
#   ~/.local/bin/sucuri                       (Qt launcher)
#   ~/.local/bin/sucuri-lvgl                  (LVGL sidecar launcher)
#   ~/.local/share/applications/sucuri.desktop + sucuri-lvgl.desktop
#   hicolor icons
#
# Assets are referenced in place under this repository; user state
# stays in ~/.config/sucuri, ~/.local/share/sucuri and
# ~/.local/cache/sucuri.
#
# Usage:
#   scripts/install.sh            # build (if needed) + install
#   scripts/install.sh --skip-build
#   scripts/install.sh --uninstall
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LIB_DIR="${HOME}/.local/lib/sucuri-qt"
BIN_DIR="${HOME}/.local/bin"
DATA_HOME="${XDG_DATA_HOME:-$HOME/.local/share}"
APPLICATIONS_DIR="$DATA_HOME/applications"
ICONS_DIR="$DATA_HOME/icons/hicolor/scalable/apps"

SKIP_BUILD=0
UNINSTALL=0
for arg in "$@"; do
  case "$arg" in
    --skip-build) SKIP_BUILD=1 ;;
    --uninstall) UNINSTALL=1 ;;
    *) echo "unknown option: $arg" >&2; exit 2 ;;
  esac
done

if [[ "$UNINSTALL" == "1" ]]; then
  rm -f "$BIN_DIR/sucuri" "$BIN_DIR/sucuri-lvgl"
  rm -f "$APPLICATIONS_DIR/sucuri.desktop" "$APPLICATIONS_DIR/sucuri-lvgl.desktop"
  rm -rf "$LIB_DIR"
  echo "removed Sucuri launchers and libraries (user data in ~/.config/sucuri kept)"
  exit 0
fi

if [[ "$SKIP_BUILD" != "1" ]]; then
  "$ROOT/scripts/build_go_backend.sh"
  cmake -S "$ROOT" -B "$ROOT/build" -DCMAKE_BUILD_TYPE=Release >/dev/null
  cmake --build "$ROOT/build" -j"$(nproc)"
fi

mkdir -p "$LIB_DIR" "$BIN_DIR" "$APPLICATIONS_DIR" "$ICONS_DIR"
# Replace via temp + rename so upgrading while the app is running does not
# fail with "Text file busy" on the executable.
copy_atomic() {
  local src="$1" dst="$2"
  local tmp="${dst}.new.$$"
  cp "$src" "$tmp"
  chmod --reference="$src" "$tmp" 2>/dev/null || chmod 755 "$tmp"
  mv -f "$tmp" "$dst"
}
if [[ -f "$ROOT/build/libsucuri_ui.so" ]]; then
  copy_atomic "$ROOT/build/libsucuri_ui.so" "$LIB_DIR/libsucuri_ui.so"
  copy_atomic "$ROOT/build/libsucuri_core.so" "$LIB_DIR/libsucuri_core.so"
  copy_atomic "$ROOT/build/sucuri" "$LIB_DIR/sucuri"
fi
if [[ -x "$ROOT/build/backend/go/sucuri-worker" ]]; then
  copy_atomic "$ROOT/build/backend/go/sucuri-worker" "$LIB_DIR/sucuri-worker"
fi
if [[ -x "$ROOT/build/sucuri-lvgl" ]]; then
  copy_atomic "$ROOT/build/sucuri-lvgl" "$LIB_DIR/sucuri-lvgl"
fi
if [[ -x "$ROOT/build/backend/go/sucuri-bridge" ]]; then
  copy_atomic "$ROOT/build/backend/go/sucuri-bridge" "$LIB_DIR/sucuri-bridge"
fi

if [[ -f "$ROOT/build/sucuri" ]]; then
cat > "$BIN_DIR/sucuri" <<EOF
#!/bin/sh
# Sucuri launcher: Qt UI (libsucuri_ui.so) + core (libsucuri_core.so)
# + Go backend worker, all under ~/.local/lib/sucuri-qt.
# Refresh with scripts/install.sh in $ROOT.
export LD_LIBRARY_PATH="\${HOME}/.local/lib/sucuri-qt\${LD_LIBRARY_PATH:+:\${LD_LIBRARY_PATH}}"
export SUCURI_WORKER="\${SUCURI_WORKER:-\${HOME}/.local/lib/sucuri-qt/sucuri-worker}"
export SUCURI_ASSETS_DIR="\${SUCURI_ASSETS_DIR:-$ROOT/assets}"
exec "\${HOME}/.local/lib/sucuri-qt/sucuri" "\$@"
EOF
chmod +x "$BIN_DIR/sucuri"
fi

if [[ -x "$ROOT/build/sucuri-lvgl" ]]; then
cat > "$BIN_DIR/sucuri-lvgl" <<EOF
#!/bin/sh
# Sucuri LVGL launcher: Go + C/LVGL sidecar + sucuri-bridge.
# Refresh with scripts/install.sh in $ROOT.
export SUCURI_BRIDGE="\${SUCURI_BRIDGE:-\${HOME}/.local/lib/sucuri-qt/sucuri-bridge}"
export SUCURI_ASSETS_DIR="\${SUCURI_ASSETS_DIR:-$ROOT/assets}"
exec "\${HOME}/.local/lib/sucuri-qt/sucuri-lvgl" "\$@"
EOF
chmod +x "$BIN_DIR/sucuri-lvgl"
fi

if [[ -f "$ROOT/build/sucuri" ]]; then
cat > "$APPLICATIONS_DIR/sucuri.desktop" <<EOF
[Desktop Entry]
Type=Application
Version=1.0
Name=Sucuri
GenericName=File Manager
Comment=Multi-pane file navigator for Linux
Exec=$BIN_DIR/sucuri %F
TryExec=$BIN_DIR/sucuri
Icon=sucuri-light
Terminal=false
Categories=System;FileTools;FileManager;
MimeType=inode/directory;
Keywords=file;manager;explorer;files;
StartupNotify=true
StartupWMClass=sucuri
EOF
fi
if [[ -x "$ROOT/build/sucuri-lvgl" ]]; then
cat > "$APPLICATIONS_DIR/sucuri-lvgl.desktop" <<EOF
[Desktop Entry]
Type=Application
Version=1.0
Name=Sucuri LVGL
GenericName=File Manager
Comment=Multi-pane file navigator (Qt-free LVGL frontend)
Exec=$BIN_DIR/sucuri-lvgl %F
TryExec=$BIN_DIR/sucuri-lvgl
Icon=sucuri-light
Terminal=false
Categories=System;FileTools;FileManager;
MimeType=inode/directory;
Keywords=file;manager;explorer;files;lvgl;
StartupNotify=true
StartupWMClass=sucuri-lvgl
EOF
fi
if [[ ! -e "$ICONS_DIR/sucuri-light.svg" && -e "$ROOT/assets/sucuri_light.svg" ]]; then
  cp "$ROOT/assets/sucuri_light.svg" "$ICONS_DIR/sucuri-light.svg"
fi
if [[ ! -e "$ICONS_DIR/sucuri-dark.svg" && -e "$ROOT/assets/sucuri_dark.svg" ]]; then
  cp "$ROOT/assets/sucuri_dark.svg" "$ICONS_DIR/sucuri-dark.svg"
fi

echo "installed: $LIB_DIR (launchers in $BIN_DIR)"
