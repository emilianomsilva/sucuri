#!/usr/bin/env bash
# Assemble the Windows release installer with Inno Setup. Run inside
# MSYS2/MINGW64 after building. Publishes sucuri-windows-x86_64-setup.exe and
# removes any stale portable zip from the output directory.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD="${SUCURI_BUILD_DIR:-$ROOT/build}"
OUT="${1:-$ROOT/dist}"
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"
STAGE="$OUT/sucuri-windows-x86_64"

APP_VERSION="${SUCURI_APP_VERSION:-0.1.2}"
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
  echo "error: Inno Setup compiler (ISCC.exe) not found; install Inno Setup 6 or set ISCC" >&2
  exit 1
fi

rm -rf "$STAGE"
mkdir -p "$STAGE/assets"
cp "$BUILD/sucuri.exe" "$STAGE/sucuri.exe"
for bin in sucuri-bridge.exe sucuri-worker.exe; do
  if [[ -x "$BUILD/backend/go/$bin" ]]; then
    cp "$BUILD/backend/go/$bin" "$STAGE/$bin"
  fi
done
cp "$ROOT/assets/emojis.json" "$STAGE/assets/"
if [[ -f "$ROOT/assets/icons/sucuri.ico" ]]; then
  cp "$ROOT/assets/icons/sucuri.ico" "$STAGE/assets/sucuri.ico"
fi
cat > "$STAGE/README.txt" <<TXT
Sucuri ${APP_VERSION} (Go + C/LVGL) for Windows
Build: ${BUILD_DATE}

Install / uninstall through the Sucuri setup installer
(sucuri-windows-x86_64-setup.exe). The installer creates a per-user
installation under %LOCALAPPDATA%\Programs\Sucuri, a Start Menu shortcut and
an uninstall entry. Silent install:
  sucuri-windows-x86_64-setup.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
TXT

# Bundle non-system DLL dependencies from the MSYS2 toolchain.
MINGW_BIN="${MSYSTEM_PREFIX:-/mingw64}/bin"
if [[ ! -d "$MINGW_BIN" ]]; then
  MINGW_BIN="/mingw64/bin"
fi

bundle_dll_by_name() {
  local name="$1"
  [[ -z "$name" ]] && return 0
  # Case-insensitive lookup in MINGW_BIN so Windows PE casing mismatches never skip a DLL.
  local src=""
  if [[ -f "$MINGW_BIN/$name" ]]; then
    src="$MINGW_BIN/$name"
  else
    src="$(find "$MINGW_BIN" -maxdepth 1 -iname "$name" -print -quit 2>/dev/null || true)"
  fi
  if [[ -n "$src" && -f "$src" ]]; then
    local base
    base="$(basename "$src")"
    if [[ ! -f "$STAGE/$base" ]]; then
      cp -f "$src" "$STAGE/$base"
      return 1
    fi
  fi
  return 0
}

collect_deps() {
  local changed=0
  local target
  for target in "$STAGE"/*.exe "$STAGE"/*.dll; do
    [[ -f "$target" ]] || continue
    while IFS= read -r dll_name; do
      [[ -z "$dll_name" ]] && continue
      if ! bundle_dll_by_name "$dll_name"; then
        changed=1
      fi
    done < <(objdump -p "$target" 2>/dev/null | awk '/DLL Name:/ {print $3}' | sort -u)
    while IFS= read -r dll_path; do
      [[ -f "$dll_path" ]] || continue
      local base
      base="$(basename "$dll_path")"
      if [[ ! -f "$STAGE/$base" ]]; then
        cp -f "$dll_path" "$STAGE/$base"
        changed=1
      fi
    done < <(ldd "$target" 2>/dev/null | awk 'tolower($3) ~ /mingw64\/bin\// {print $3}' | sort -u)
  done
  return "$changed"
}

# First pass finds direct EXE imports (including SDL2.dll).
while :; do
  if collect_deps; then
    break
  fi
done

# MSYS2's SDL2 package may be sdl2-compat: SDL2.dll loads SDL3.dll dynamically
# at runtime (not visible in static import tables). Bundle SDL3.dll whenever
# present next to SDL2.dll, then re-run dependency collection so every
# transitive DLL required by SDL3.dll is also staged.
if [[ -f "$STAGE/SDL2.dll" ]]; then
  SDL3_DLL=""
  for cand in \
    "$MINGW_BIN/SDL3.dll" \
    "${MINGW_PREFIX:-/mingw64}/bin/SDL3.dll" \
    "/mingw64/bin/SDL3.dll"; do
    if [[ -f "$cand" ]]; then
      SDL3_DLL="$cand"
      break
    fi
  done
  if [[ -n "$SDL3_DLL" ]]; then
    cp -f "$SDL3_DLL" "$STAGE/SDL3.dll"
  elif grep -aq 'SDL3' "$STAGE/SDL2.dll"; then
    echo "error: SDL2.dll is the sdl2-compat wrapper but SDL3.dll was not found" >&2
    exit 1
  fi
fi

# Fixed-point pass over all staged EXEs and DLLs (now including SDL3.dll).
for _ in 1 2 3 4 5 6; do
  if collect_deps; then
    break
  fi
done

echo "Staged Windows payload:"
ls -lh "$STAGE"/*.exe "$STAGE"/*.dll 2>/dev/null || true

WIN_STAGE="$(cygpath -w "$STAGE" 2>/dev/null || printf '%s' "$STAGE")"
WIN_OUT="$(cygpath -w "$OUT" 2>/dev/null || printf '%s' "$OUT")"
WIN_ISS="$(cygpath -w "$ROOT/packaging/windows/sucuri.iss" 2>/dev/null || printf '%s' "$ROOT/packaging/windows/sucuri.iss")"

rm -f "$OUT/sucuri-windows-x86_64-setup.exe" "$OUT/sucuri-windows-x86_64.zip"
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
