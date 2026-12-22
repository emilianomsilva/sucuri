#!/usr/bin/env bash
# Assemble the Linux release tarball from an existing build.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD="${SUCURI_BUILD_DIR:-$ROOT/build}"
OUT="${1:-$ROOT/dist}"
STAGE="$OUT/stage-linux"

rm -rf "$STAGE"
mkdir -p "$STAGE/assets" "$STAGE/lib"
cp "$BUILD/sucuri" "$STAGE/sucuri"
if [[ -x "$BUILD/backend/go/sucuri-bridge" ]]; then
  cp "$BUILD/backend/go/sucuri-bridge" "$STAGE/sucuri-bridge"
fi
cp "$ROOT/assets/emojis.json" "$STAGE/assets/"
cp "$ROOT/assets/sucuri_light.svg" "$ROOT/assets/sucuri_dark.svg" "$STAGE/assets/" 2>/dev/null || true
if [[ -d "$ROOT/assets/icons" ]]; then
  cp -a "$ROOT/assets/icons" "$STAGE/assets/icons"
fi
SDL_LIB=""
if command -v ldconfig >/dev/null 2>&1; then
  SDL_LIB="$( (ldconfig -p 2>/dev/null || true) | awk '/libSDL2-2.0\.so\.0 \(/{print $NF; exit}')"
fi
if [[ -z "$SDL_LIB" ]] && command -v ldd >/dev/null 2>&1; then
  SDL_LIB="$( (ldd "$BUILD/sucuri" 2>/dev/null || true) | awk '/libSDL2-2.0\.so\.0/ {print $3; exit}')"
fi
if [[ -n "$SDL_LIB" && -f "$SDL_LIB" ]]; then
  cp -L "$SDL_LIB" "$STAGE/lib/"
fi
cat > "$STAGE/README.txt" <<'TXT'
Sucuri (Go + C/LVGL)
Run: ./sucuri [directory]
Or install with the release installer:
  curl -fsSL https://github.com/emilianomsilva/sucuri/releases/latest/download/install.sh | sh
TXT
tar -czf "$OUT/sucuri-linux-x86_64.tar.gz" -C "$STAGE" .
rm -rf "$STAGE"
echo "packaged $OUT/sucuri-linux-x86_64.tar.gz"
