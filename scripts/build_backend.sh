#!/usr/bin/env bash
# Build the Goose backend (backend/goose/sucuri.goose) ->
# build/backend/goose/sucuri-worker.
# The monolith binary selects its module from argv[1] (see contracts/);
# the core spawns it as `sucuri-worker <module>` per Protocol v1 module.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="$ROOT/build/backend/goose"

EXPECTED_VERSION="${GOOSE_EXPECTED_VERSION:-2026.6}"
actual_version="$(goose --version | head -1)"
case "$actual_version" in
  *"$EXPECTED_VERSION"*) ;;
  *)
    echo "error: expected goose v$EXPECTED_VERSION, found: $actual_version" >&2
    echo "set GOOSE_EXPECTED_VERSION to override the pin" >&2
    exit 1
    ;;
esac

cd "$ROOT/backend/goose"
goose build --offline sucuri.goose
mkdir -p "$OUT"
cp "$ROOT/backend/goose/sucuri-worker" "$OUT/sucuri-worker"
rm -f "$ROOT/backend/goose/sucuri-worker"
echo "built $OUT/sucuri-worker"
