#!/usr/bin/env bash
# Regenerate the LVGL C code received from the external JSON->LVGL code
# generator for the pure-JSON UI sources under frontend/lvgl/ui/.
# The generated C is committed, so normal builds never need the generator.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CHECK=0
if [[ "${1:-}" == "--check" ]]; then
  CHECK=1
elif [[ $# -gt 0 ]]; then
  echo "usage: $0 [--check]" >&2
  exit 2
fi
CODEGEN="${UI_CODEGEN:-}"
if [[ -z "$CODEGEN" || ! -x "$CODEGEN" ]]; then
  echo "error: set UI_CODEGEN to the external JSON->LVGL generator executable" >&2
  exit 1
fi
OUT="$ROOT/frontend/lvgl/generated"
TMP="$(mktemp -d "${TMPDIR:-/tmp}/sucuri-lvgl-gen.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP"
"$CODEGEN" validate "$ROOT/frontend/lvgl/ui/app.json"
"$CODEGEN" convert "$ROOT/frontend/lvgl/ui/app.json" --to lvgl -o "$TMP"
expected=(ui_lvgl.c ui_lvgl.h ui_icons.c ui_icons.h ui_fonts.c ui_fonts.h ui_assets.c ui_assets.h)
if [[ "$CHECK" == "1" ]]; then
  status=0
  for f in "${expected[@]}"; do
    if [[ -f "$TMP/$f" || -f "$OUT/$f" ]]; then
      if ! cmp -s "$TMP/$f" "$OUT/$f"; then
        echo "out of sync: frontend/lvgl/generated/$f (run tools/regen_ui.sh)" >&2
        status=1
      fi
    fi
  done
  [[ "$status" == "0" ]] && echo "LVGL generated files are up to date"
  exit "$status"
fi
mkdir -p "$OUT"
rm -f "$OUT"/ui_lvgl.c "$OUT"/ui_lvgl.h "$OUT"/ui_icons.c "$OUT"/ui_icons.h "$OUT"/ui_fonts.c "$OUT"/ui_fonts.h "$OUT"/ui_assets.c "$OUT"/ui_assets.h
for f in "${expected[@]}"; do
  if [[ -f "$TMP/$f" ]]; then cp "$TMP/$f" "$OUT/$f"; fi
done
echo "regenerated LVGL C in $OUT"
