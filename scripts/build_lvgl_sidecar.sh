#!/usr/bin/env bash
# Build the Sucuri Go + C(LVGL) application. The C UI is generated from
# frontend/lvgl/ui JSON via tools/regen_ui.sh and committed under
# frontend/lvgl/generated, so this build never invokes the UI generator.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD="${SUCURI_BUILD_DIR:-$ROOT/build}"
LVGL_DIR="${LVGL_SOURCE_DIR:-}"
if [[ -z "$LVGL_DIR" && -f "$ROOT/third_party/lvgl/lvgl.h" ]]; then
  LVGL_DIR="$ROOT/third_party/lvgl"
fi
if [[ -z "$LVGL_DIR" && -f "$ROOT/vendor/lvgl/lvgl.h" ]]; then
  LVGL_DIR="$ROOT/vendor/lvgl"
fi
if [[ -z "$LVGL_DIR" || ! -f "$LVGL_DIR/lvgl.h" ]]; then
  echo "error: LVGL source not found (set LVGL_SOURCE_DIR to the LVGL v9.6.1 tree)" >&2
  exit 1
fi
CMAKE="${CMAKE:-cmake}"
"$CMAKE" -S "$ROOT" -B "$BUILD" -DLVGL_SOURCE_DIR="$LVGL_DIR" >/dev/null
"$CMAKE" --build "$BUILD" --target sucuri_app -j"$(nproc)"
echo "built $BUILD/sucuri"
