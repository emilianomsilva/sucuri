# Protocol and backend connection

## Current recommendation: in-process Go API first

The shipping Sucuri app and its Go backend are written in Go and built from the
same repository. The application therefore calls the backend through
`backend/go/appservice` directly. This is the primary contract:

- no child process spawn
- no stdio pipe framing
- no JSON encode/decode per request/event
- one executable for the Windows setup installer distribution (plus DLLs/assets)
- events are delivered through a buffered Go channel
- requests are dispatched in FIFO order by a single worker loop, preserving
  ordering of state-changing UI commands/layout/settings while backend jobs
  remain asynchronous

`frontend/lvgl/go/bridge.go` still supports an explicit subprocess mode for
compatibility:

```sh
SUCURI_BRIDGE=/path/to/sucuri-bridge ./build/sucuri
# or
./build/sucuri --bridge /path/to/sucuri-bridge
```

When neither is supplied, no bridge binary is needed.

## Protocol v1 (optional compatibility bridge)

`contracts/protocol_v1.schema.json` defines the existing wire format:

- framing: `[uint32 big-endian payload length][UTF-8 JSON payload]`
- envelopes: `request`, `response`, `event`, `error`
- control: `protocol.hello`, `protocol.cancel`, `protocol.flow`,
  `protocol.shutdown`
- paths: POSIX absolute, Windows absolute and UNC paths round-trip unchanged;
  virtual URIs are opaque
- UI clipboard helper methods: `ui.clipboard_read` for text and
  `ui.clipboard_read_files` for external file lists (returns `paths` and `cut`);
  passthrough actions `clipboard.write_text` / `clipboard.write_files`
- error codes: stable codes from the schema

This is kept for `sucuri-worker`, the archived Qt+Go path, and `sucuri-bridge`
compatibility/tests. It is not used by the default LVGL app path.

## If an out-of-process contract is ever needed

Prefer, in order:

1. **In-process Go API** (current)
2. **Length-prefixed Protobuf messages** over stdio or a local Unix domain
   socket / Windows named pipe, with **separate raw binary frames** for
   thumbnails, images and PDF/PTY payloads instead of base64 strings
3. **MessagePack/CBOR** if a binary encoding with minimal migration from the
   existing map-based handlers is prioritized over a typed schema

Avoid localhost TCP, and do not use `encoding/gob` as a public contract. The
largest real cost today is base64 binary payloads on the protocol path; the
in-process service keeps data in Go memory and skips that stage.
