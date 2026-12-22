# Sucuri Go sidecar

Compiled Go backend implementing Sucuri Protocol v1
(`contracts/protocol_v1.schema.json`). One binary serves every module:

```
sucuri-worker <module>   # fs config session system transfer pty search
                         # sizer watch archive hash thumb pdf
sucuri-bridge            # UI Protocol v1 bridge for the JSON-generated LVGL sidecar
```

Build (offline, standard library only, no cgo):

```
scripts/build_go_backend.sh   # -> build/backend/go/{sucuri-worker,sucuri-bridge}
```

Layout:

- `cmd/sucuri-worker` — process entry point, module selection.
- `internal/protocol` — length-prefixed `[u32 BE][JSON]` framing and envelopes.
- `internal/store` — XDG state, atomic JSON writes, metadata-kv, starred/recent,
  folder views, settings/session/themes, and GTK bookmarks interop.
- `internal/backend` — request dispatch, module handlers, background jobs,
  event streaming, cancellation, filesystem mutations, virtual locations,
  drives/mountable devices and hotplug monitor, search/sizer/watch, transfers,
  PTY, archives, hashing, thumbnails and PDF tooling.
- `internal/bridge` — UI-neutral `ui.*`/`bridge.*` protocol surface consumed by
  `sucuri-bridge` (frontend/lvgl sidecar).

Run tests:

```
cd backend/go
go test -race ./...
```

The Python cross-component probe is `tests/test_backend_protocol.py`.
