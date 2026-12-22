#!/usr/bin/env bash
# Build the Go sidecar binaries (backend/go) ->
# build/backend/go/sucuri-worker and build/backend/go/sucuri-bridge.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="$ROOT/build/backend/go"
if ! command -v go >/dev/null 2>&1; then
  echo "error: Go toolchain (go) not found in PATH" >&2
  exit 1
fi
mkdir -p "$OUT"
cd "$ROOT/backend/go"
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$OUT/sucuri-worker" ./cmd/sucuri-worker
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$OUT/sucuri-bridge" ./cmd/sucuri-bridge
echo "built $OUT/sucuri-worker"
echo "built $OUT/sucuri-bridge"
