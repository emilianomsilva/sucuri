# Sucuri Go backend

Compiled Go backend implementing Sucuri's module layer, in-process service and
optional Protocol v1 binaries.

```
sucuri-worker <module>   # fs config session system transfer pty search
                         # sizer watch archive hash thumb pdf
sucuri-bridge            # optional UI Protocol v1 bridge over stdio
```

The primary Sucuri app imports `sucuri/worker/appservice`, which creates the
bridge + all modules in the same process and delivers events directly to Go.
No bridge process or JSON IPC is required by default. `sucuri-bridge` remains
for compatibility when `SUCURI_BRIDGE`/`--bridge` is set and for protocol
tests; `sucuri-worker` serves external/legacy frontends (see the archived
`ugly-ducling` repository).

Build (standard library only, no cgo):

```
scripts/build_go_backend.sh   # -> build/backend/go/{sucuri-worker,sucuri-bridge}
```

Layout:

- `appservice/` — public in-process service facade for the C/LVGL frontend
- `cmd/sucuri-worker/` — protocol worker entry point, module selection
- `cmd/sucuri-bridge/` — optional Protocol v1 stdio bridge
- `internal/protocol` — length-prefixed `[u32 BE][JSON]` framing/envelopes
- `internal/store` — platform state (XDG/AppData), atomic JSON writes,
  metadata-kv, starred/recent, settings/session/themes, bookmarks
- `internal/backend` — dispatch, handlers, jobs, event streaming,
  cancellation, mutations, virtual locations, drives/mountables, search/sizer/
  watch, transfers, PTY, archives, hashing, thumbnails and PDF tooling
- `internal/bridge` — UI-neutral `ui.*`/`bridge.*` surface; supports stdio and
  in-process event sink/direct dispatch

Tests:

```
cd backend/go
go test ./...
```

Cross-component protocol probes: `tests/test_backend_protocol.py` and
`tests/test_bridge_protocol.py`.
