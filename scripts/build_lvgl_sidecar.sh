#!/usr/bin/env bash
# Build the Go + C(LVGL) sidecar. The C UI is generated from frontend/lvgl/ui
# JSON via tools/regen_ui.sh and committed under frontend/lvgl/generated, so
# this build never invokes the UI generator.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD="${SUCURI_BUILD_DIR:-$ROOT/build}"
LVGL_DIR="${SUCURI_LVGL_DIR:-}"
if [[ -z "$LVGL_DIR" && -f "$ROOT/third_party/lvgl/lvgl.h" ]]; then
  LVGL_DIR="$ROOT/third_party/lvgl"
fi
if [[ -z "$LVGL_DIR" && -f "$ROOT/vendor/lvgl/lvgl.h" ]]; then
  LVGL_DIR="$ROOT/vendor/lvgl"
fi
if [[ -z "$LVGL_DIR" || ! -f "$LVGL_DIR/lvgl.h" ]]; then
  echo "error: LVGL source not found (set SUCURI_LVGL_DIR to the LVGL v9.6.1 tree)" >&2
  exit 1
fi
CMAKE="${CMAKE:-cmake}"
"$CMAKE" -S "$ROOT" -B "$BUILD" -DSUCURI_LVGL_DIR="$LVGL_DIR" >/dev/null
"$CMAKE" --build "$BUILD" --target sucuri_lvgl_ui -j"$(nproc)"
STAMP="$(sha256sum "$BUILD/frontend/lvgl/libsucuri_lvgl_ui.a" | awk '{print $1}')"
cd "$ROOT/frontend/lvgl/go"
CGO_ENABLED=1 \
GOCACHE="${GOCACHE:-$BUILD/go-cache}" \
CGO_CFLAGS="-DLV_CONF_INCLUDE_SIMPLE -I$ROOT/frontend/lvgl -I$ROOT/frontend/lvgl/c -I$ROOT/frontend/lvgl/generated -I$LVGL_DIR -I$LVGL_DIR/include" \
CGO_LDFLAGS="-L$BUILD/frontend/lvgl -L$BUILD/lvgl -lsucuri_lvgl_ui -llvgl -lSDL2 -lm -lpthread -ldl" \
  go build -trimpath -ldflags "-X main.buildStamp=$STAMP" -o "$BUILD/sucuri-lvgl" .
echo "built $BUILD/sucuri-lvgl"
