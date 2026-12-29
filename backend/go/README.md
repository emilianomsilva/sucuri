# Sucuri Go backend sidecar (compatibility)

Maintained Go implementation of Sucuri's module layer and Protocol v1 bridge.
The Blood backend in `backend/blood/` is the default; this Go backend remains
buildable and tested as the compatibility sidecar.

```
sucuri-worker <module>   # fs config session system transfer pty search
                         # sizer watch archive hash thumb pdf
sucuri-bridge            # UI Protocol v1 bridge over stdio
```

The LVGL frontend always launches a subprocess bridge and selects Blood by
default. Set `SUCURI_BACKEND=go` to select the installed Go sidecar
(`sucuri-bridge-go`) or `SUCURI_BRIDGE=/path/to/sucuri-bridge` to choose an
explicit binary. The Go `appservice/` package remains as the original
in-process compatibility API for external callers.

Build (standard library only, no cgo):

```
scripts/build_go_backend.sh   # -> build/backend/go/{sucuri-worker,sucuri-bridge}
```

Tests:

```
cd backend/go
go test ./...
```

Cross-component protocol probes: `tests/test_backend_protocol.py` and
`tests/test_bridge_protocol.py`.
