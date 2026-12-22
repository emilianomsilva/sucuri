#!/usr/bin/env bash
# Install Sucuri (Qt UI + Go backends + JSON-generated LVGL sidecar) for the
# current user:
#   ~/.local/lib/sucuri-qt/{sucuri,sucuri_ui.so,sucuri_core.so,sucuri-worker,
#                           sucuri-lvgl,sucuri-bridge}
#   ~/.local/bin/sucuri                       (Qt launcher)
#   ~/.local/bin/sucuri-lvgl                  (LVGL sidecar launcher)
#   ~/.local/share/applications/sucuri.desktop + sucuri-lvgl.desktop
#   hicolor + pixmap icons (window + launcher icons on every X11/Wayland desktop)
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
HICOLOR_DIR="$DATA_HOME/icons/hicolor"
ALT_HICOLOR_DIR="$HOME/.icons/hicolor"
PIXMAPS_DIR="$DATA_HOME/pixmaps"
ALT_PIXMAPS_DIR="$HOME/.local/share/pixmaps"
ICON_SIZES=(16 24 32 48 64 128 256 512 1024)

SKIP_BUILD=0
UNINSTALL=0
for arg in "$@"; do
  case "$arg" in
    --skip-build) SKIP_BUILD=1 ;;
    --uninstall) UNINSTALL=1 ;;
    *) echo "unknown option: $arg" >&2; exit 2 ;;
  esac
done

remove_icons() {
  local root size name
  for root in "$HICOLOR_DIR" "$ALT_HICOLOR_DIR"; do
    for size in "${ICON_SIZES[@]}"; do
      for name in sucuri sucuri-light sucuri-dark; do
        rm -f "$root/${size}x${size}/apps/${name}.png"
      done
    done
    for name in sucuri sucuri-light sucuri-dark; do
      rm -f "$root/scalable/apps/${name}.svg"
    done
    rm -f "$root/icon-theme.cache"
  done
  for root in "$PIXMAPS_DIR" "$ALT_PIXMAPS_DIR"; do
    for name in sucuri sucuri-light sucuri-dark; do
      rm -f "$root/${name}.png"
    done
  done
  rm -f "$DATA_HOME/icons/sucuri.png" "$HOME/.icons/sucuri.png"
}

if [[ "$UNINSTALL" == "1" ]]; then
  rm -f "$BIN_DIR/sucuri" "$BIN_DIR/sucuri-lvgl"
  rm -f "$APPLICATIONS_DIR/sucuri.desktop" "$APPLICATIONS_DIR/sucuri-lvgl.desktop"
  rm -rf "$LIB_DIR"
  remove_icons
  echo "removed Sucuri launchers, libraries and icons (user data in ~/.config/sucuri kept)"
  exit 0
fi

if [[ "$SKIP_BUILD" != "1" ]]; then
  "$ROOT/scripts/build_go_backend.sh"
  cmake -S "$ROOT" -B "$ROOT/build" -DCMAKE_BUILD_TYPE=Release >/dev/null
  cmake --build "$ROOT/build" -j"$(nproc)"
fi

mkdir -p "$LIB_DIR" "$BIN_DIR" "$APPLICATIONS_DIR" "$DATA_HOME/icons" "$DATA_HOME/pixmaps"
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
Icon=sucuri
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
Icon=sucuri
Terminal=false
Categories=System;FileTools;FileManager;
MimeType=inode/directory;
Keywords=file;manager;explorer;files;lvgl;
StartupNotify=true
StartupWMClass=sucuri-lvgl
EOF
fi
install_icon_theme() {
  local root="$1" size dir name src
  for size in "${ICON_SIZES[@]}"; do
    dir="$root/${size}x${size}/apps"
    mkdir -p "$dir"
    for name in sucuri sucuri-light sucuri-dark; do
      case "$name" in
        sucuri-dark) src="$ROOT/assets/icons/sucuri-dark-${size}.png" ;;
        *) src="$ROOT/assets/icons/sucuri-light-${size}.png" ;;
      esac
      if [[ -f "$src" ]]; then
        cp -f "$src" "$dir/${name}.png"
      fi
    done
  done
  dir="$root/scalable/apps"
  mkdir -p "$dir"
  [[ -f "$ROOT/assets/sucuri_light.svg" ]] && cp -f "$ROOT/assets/sucuri_light.svg" "$dir/sucuri.svg"
  [[ -f "$ROOT/assets/sucuri_light.svg" ]] && cp -f "$ROOT/assets/sucuri_light.svg" "$dir/sucuri-light.svg"
  [[ -f "$ROOT/assets/sucuri_dark.svg" ]] && cp -f "$ROOT/assets/sucuri_dark.svg" "$dir/sucuri-dark.svg"
}

install_pixmaps() {
  local dir="$1" name src
  mkdir -p "$dir"
  for name in sucuri sucuri-light sucuri-dark; do
    if [[ "$name" == "sucuri-dark" ]]; then
      src="$ROOT/assets/icons/sucuri-dark-256.png"
    else
      src="$ROOT/assets/icons/sucuri-light-256.png"
    fi
    [[ -f "$src" ]] && cp -f "$src" "$dir/${name}.png"
  done
}

refresh_icon_caches() {
  local root
  for root in "$HICOLOR_DIR" "$ALT_HICOLOR_DIR"; do
    [[ -d "$root" ]] || continue
    if [[ ! -f "$root/index.theme" && -f /usr/share/icons/hicolor/index.theme ]]; then
      cp -f /usr/share/icons/hicolor/index.theme "$root/index.theme"
    fi
    if command -v gtk-update-icon-cache >/dev/null 2>&1; then
      gtk-update-icon-cache -f -t "$root" >/dev/null 2>&1 || rm -f "$root/icon-theme.cache" 2>/dev/null || true
    fi
  done
  if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "$APPLICATIONS_DIR" >/dev/null 2>&1 || true
  fi
  if command -v xdg-desktop-menu >/dev/null 2>&1; then
    xdg-desktop-menu forceupdate >/dev/null 2>&1 || true
  fi
  local sycoca
  for sycoca in kbuildsycoca6 kbuildsycoca5; do
    if command -v "$sycoca" >/dev/null 2>&1; then
      "$sycoca" --noincremental >/dev/null 2>&1 || true
      break
    fi
  done
}

install_icon_theme "$HICOLOR_DIR"
if [[ "$ALT_HICOLOR_DIR" != "$HICOLOR_DIR" ]]; then
  install_icon_theme "$ALT_HICOLOR_DIR"
fi
install_pixmaps "$PIXMAPS_DIR"
if [[ "$ALT_PIXMAPS_DIR" != "$PIXMAPS_DIR" ]]; then
  install_pixmaps "$ALT_PIXMAPS_DIR"
fi
[[ -f "$ROOT/assets/icons/sucuri-light-256.png" ]] && cp -f "$ROOT/assets/icons/sucuri-light-256.png" "$DATA_HOME/icons/sucuri.png"
if [[ -d "$HOME/.icons" && "$ALT_HICOLOR_DIR" != "$HICOLOR_DIR" && -f "$ROOT/assets/icons/sucuri-light-256.png" ]]; then
  cp -f "$ROOT/assets/icons/sucuri-light-256.png" "$HOME/.icons/sucuri.png"
fi
refresh_icon_caches

echo "installed: $LIB_DIR (launchers in $BIN_DIR, icons in $HICOLOR_DIR)"
