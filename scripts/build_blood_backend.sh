#!/usr/bin/env bash
# Build the Sucuri Blood backend in both bridge and module-worker roles.
# The same executable serves as sucuri-bridge (no args) and sucuri-worker <module>.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="$ROOT/build/backend/blood"
if ! command -v blood >/dev/null 2>&1; then
  echo "error: blood toolchain not found in PATH" >&2
  exit 1
fi
mkdir -p "$OUT"
EXE=""
case "$(uname -s 2>/dev/null || true)" in
  MINGW*|MSYS*|CYGWIN*) EXE=".exe" ;;
esac
cd "$ROOT/backend/blood"
if [[ -f package.lock ]]; then
  blood pkg fetch
fi
blood build -o "$OUT/sucuri-bridge$EXE"
cp -f "$OUT/sucuri-bridge$EXE" "$OUT/sucuri-worker$EXE"
echo "built $OUT/sucuri-bridge$EXE"
echo "built $OUT/sucuri-worker$EXE (same Blood binary, module-worker mode)"
