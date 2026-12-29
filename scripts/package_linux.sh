#!/usr/bin/env bash
# Assemble the Linux release tarball for the pure-Blood native Sucuri UI.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD="${SUCURI_BUILD_DIR:-$ROOT/build}"
OUT="${1:-$ROOT/dist}"
STAGE="$OUT/stage-linux"

mkdir -p "$OUT"
rm -rf "$STAGE"
mkdir -p "$STAGE/assets" "$STAGE/fonts"

if [[ -x "$BUILD/sucuri-blood" ]]; then
  cp "$BUILD/sucuri-blood" "$STAGE/sucuri"
elif [[ -x "$BUILD/sucuri" ]]; then
  cp "$BUILD/sucuri" "$STAGE/sucuri"
else
  echo "error: sucuri binary not found in $BUILD" >&2
  exit 1
fi
chmod 755 "$STAGE/sucuri"

# Bundle complete filetype & 3D icon packs (including Obsidian 3D), app icons, and emojis.
if [[ -d "$ROOT/frontend/lvgl/ui/assets" ]]; then
  cp -a "$ROOT/frontend/lvgl/ui/assets/." "$STAGE/assets/"
fi
cp -f "$ROOT/assets/emojis.json" "$STAGE/assets/"
cp -f "$ROOT/assets/sucuri_light.svg" "$ROOT/assets/sucuri_dark.svg" "$STAGE/assets/" 2>/dev/null || true
if [[ -d "$ROOT/assets/icons" ]]; then
  mkdir -p "$STAGE/assets/icons"
  cp -a "$ROOT/assets/icons/." "$STAGE/assets/icons/"
fi

# Bundle Lucide icon font and DejaVu UI/Mono fonts.
if [[ -d "$ROOT/frontend/lvgl/ui/fonts" ]]; then
  cp -a "$ROOT/frontend/lvgl/ui/fonts/." "$STAGE/fonts/"
fi

cat > "$STAGE/README.txt" <<'TXT'
Sucuri File Manager (Pure Blood 0.0.26 Native UI + wgpu-native)
Run: ./sucuri [directory]
Install via curl (Linux x86_64):
  curl -fsSL https://github.com/emilianomsilva/sucuri/releases/latest/download/install.sh | bash
TXT

tar -czf "$OUT/sucuri-linux-x86_64.tar.gz" -C "$STAGE" .
rm -rf "$STAGE"
echo "packaged $OUT/sucuri-linux-x86_64.tar.gz"
