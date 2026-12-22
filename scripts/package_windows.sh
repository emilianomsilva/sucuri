#!/usr/bin/env bash
# Assemble the Windows release zip. Run inside MSYS2/MINGW64 after building.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD="${SUCURI_BUILD_DIR:-$ROOT/build}"
OUT="${1:-$ROOT/dist}"
STAGE="$OUT/sucuri-windows-x86_64"

rm -rf "$STAGE"
mkdir -p "$STAGE/assets"
cp "$BUILD/sucuri.exe" "$STAGE/sucuri.exe"
for bin in sucuri-bridge.exe sucuri-worker.exe; do
  [[ -x "$BUILD/backend/go/$bin" ]] && cp "$BUILD/backend/go/$bin" "$STAGE/$bin"
done
cp "$ROOT/assets/emojis.json" "$STAGE/assets/"
cat > "$STAGE/README.txt" <<'TXT'
Sucuri (Go + C/LVGL) for Windows
Run sucuri.exe from this folder.
Install / create a Start Menu shortcut with PowerShell:
  irm https://github.com/emilianomsilva/sucuri/releases/latest/download/install.ps1 | iex
TXT

# Bundle non-system DLL dependencies from the MSYS2 toolchain.
for exe in "$STAGE"/*.exe; do
  while IFS= read -r dll; do
    [[ -f "$dll" ]] && cp -n "$dll" "$STAGE/" || true
  done < <(ldd "$exe" 2>/dev/null | awk '/=> \/mingw64\/bin\// {print $3}' | sort -u)
done

if command -v zip >/dev/null 2>&1; then
  (cd "$OUT" && rm -f sucuri-windows-x86_64.zip && zip -qr sucuri-windows-x86_64.zip sucuri-windows-x86_64)
else
  (cd "$OUT" && rm -f sucuri-windows-x86_64.zip && 7z a -tzip sucuri-windows-x86_64.zip sucuri-windows-x86_64 >/dev/null)
fi
rm -rf "$STAGE"
echo "packaged $OUT/sucuri-windows-x86_64.zip"
