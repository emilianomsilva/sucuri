# Sucuri backend sidecars

The repository maintains two Protocol v1-compatible backend sidecars:

- **Blood (`blood/`)** — default backend. One executable provides both roles:
  - `sucuri-bridge` (no arguments): UI bridge over stdin/stdout.
  - `sucuri-worker <module>`: module worker for protocol probes and external clients.
- **Go (`go/`)** — maintained compatibility backend built from the original
  module/bridge implementation:
  - `sucuri-bridge` and `sucuri-worker <module>` under `build/backend/go/`.

Build:

```sh
scripts/build_backends.sh
# or individually:
scripts/build_blood_backend.sh   # fetches locked Blood packages, then builds
                                 # build/backend/blood/{sucuri-bridge,sucuri-worker}
scripts/build_go_backend.sh      # -> build/backend/go/{sucuri-bridge,sucuri-worker}
```

Blood packages are pinned in `backend/blood/package.lock` (Blood toolchain and
packages at v0.0.25); `scripts/build_blood_backend.sh` runs `blood pkg fetch`
before compiling so clean CI workspaces build reproducibly.

Installed layouts put Blood at `sucuri-bridge`/`sucuri-worker` and the Go
compatibility sidecars at `sucuri-bridge-go`/`sucuri-worker-go`. The frontend
uses Blood by default; select the Go sidecar with `SUCURI_BACKEND=go` or an
explicit `SUCURI_BRIDGE`/`--bridge PATH`.

Tests:

```sh
cd backend/blood && blood test
cd backend/go && go test ./...
python3 tests/test_bridge_protocol.py build/backend/blood/sucuri-bridge
python3 tests/test_bridge_protocol.py build/backend/go/sucuri-bridge
python3 tests/test_backend_protocol.py build/backend/blood/sucuri-worker
python3 tests/test_backend_protocol.py build/backend/go/sucuri-worker
```
