#!/usr/bin/env bash
# Assemble the Windows release installer (Inno Setup 6) for the pure-Blood native Sucuri UI.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD="${SUCURI_BUILD_DIR:-$ROOT/build}"
OUT="${1:-$ROOT/dist}"
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"
STAGE="$OUT/sucuri-windows-x86_64"

APP_VERSION="${SUCURI_APP_VERSION:-0.1.0}"
APP_NUMERIC="${SUCURI_NUMERIC_VERSION:-${APP_VERSION%%-*}}"
if [[ "$APP_NUMERIC" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  APP_NUMERIC="${APP_NUMERIC}.0"
fi
BUILD_DATE="${SUCURI_BUILD_DATE:-$(date -u +%Y-%m-%d)}"

ISCC="${ISCC:-}"
if [[ -z "$ISCC" ]]; then
  for cand in \
    "/c/Program Files (x86)/Inno Setup 6/ISCC.exe" \
    "/c/Program Files/Inno Setup 6/ISCC.exe" \
    "$(command -v ISCC.exe 2>/dev/null || true)" \
    "$(command -v iscc 2>/dev/null || true)"; do
    if [[ -n "$cand" && -x "$cand" ]]; then
      ISCC="$cand"
      break
    fi
  done
fi
if [[ -z "$ISCC" || ! -x "$ISCC" ]]; then
  echo "error: Inno Setup compiler (ISCC.exe) not found" >&2
  exit 1
fi

rm -rf "$STAGE"
mkdir -p "$STAGE/assets" "$STAGE/fonts"
cp "$BUILD/sucuri.exe" "$STAGE/sucuri.exe"

# Copy any runtime DLLs emitted alongside sucuri.exe (e.g. wgpu_native.dll).
for dll in "$BUILD"/*.dll; do
  [[ -f "$dll" ]] && cp -f "$dll" "$STAGE/"
done

if [[ -d "$ROOT/frontend/lvgl/ui/assets" ]]; then
  cp -a "$ROOT/frontend/lvgl/ui/assets/." "$STAGE/assets/"
fi
cp -f "$ROOT/assets/emojis.json" "$STAGE/assets/"
if [[ -f "$ROOT/assets/icons/sucuri.ico" ]]; then
  cp -f "$ROOT/assets/icons/sucuri.ico" "$STAGE/assets/sucuri.ico"
fi
if [[ -d "$ROOT/frontend/lvgl/ui/fonts" ]]; then
  cp -a "$ROOT/frontend/lvgl/ui/fonts/." "$STAGE/fonts/"
fi

cat > "$STAGE/README.txt" <<TXT
Sucuri File Manager ${APP_VERSION} (Pure Blood 0.0.26 Native UI + wgpu-native)
Build: ${BUILD_DATE}

Per-user installation under %LOCALAPPDATA%\Programs\Sucuri.
Silent install:
  sucuri-windows-x86_64-setup.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
TXT

echo "Staged Windows payload:"
ls -lh "$STAGE"/*.exe "$STAGE"/*.dll 2>/dev/null || true

WIN_STAGE="$(cygpath -w "$STAGE" 2>/dev/null || printf '%s' "$STAGE")"
WIN_OUT="$(cygpath -w "$OUT" 2>/dev/null || printf '%s' "$OUT")"
WIN_ISS="$(cygpath -w "$ROOT/packaging/windows/sucuri.iss" 2>/dev/null || printf '%s' "$ROOT/packaging/windows/sucuri.iss")"

rm -f "$OUT/sucuri-windows-x86_64-setup.exe"
MSYS2_ARG_CONV_EXCL='*' "$ISCC" /Qp \
  "/DAppVersion=$APP_VERSION" \
  "/DAppNumericVersion=$APP_NUMERIC" \
  "/DBuildDate=$BUILD_DATE" \
  "/DStageDir=$WIN_STAGE" \
  "/DOutputDir=$WIN_OUT" \
  "$WIN_ISS"

rm -rf "$STAGE"
if [[ ! -s "$OUT/sucuri-windows-x86_64-setup.exe" ]]; then
  echo "error: Inno Setup did not produce $OUT/sucuri-windows-x86_64-setup.exe" >&2
  exit 1
fi
echo "packaged $OUT/sucuri-windows-x86_64-setup.exe (version $APP_VERSION, build $BUILD_DATE)"
