#!/usr/bin/env bash
# Build both maintained backend sidecars:
#   build/backend/blood/{sucuri-bridge,sucuri-worker}  (default)
#   build/backend/go/{sucuri-bridge,sucuri-worker}     (compatibility)
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
"$ROOT/scripts/build_blood_backend.sh"
"$ROOT/scripts/build_go_backend.sh"
