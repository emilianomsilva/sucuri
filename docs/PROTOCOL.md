# Protocol and backend connection

## Current integration: backend bridge subprocess

The Go/C/LVGL frontend launches a backend sidecar (`sucuri-bridge`, no
arguments) as a child process and speaks Protocol v1 over stdin/stdout. Blood
is the default backend; the maintained Go compatibility sidecar is selected
with `SUCURI_BACKEND=go`. An explicit `SUCURI_BRIDGE` or `--bridge PATH` selects
any compatible sidecar binary. `frontend/lvgl/go/bridge.go` always uses the
subprocess path.

- framing: `[uint32 big-endian payload length][UTF-8 JSON payload]`
- one long-lived child process per UI; requests are pipelined and responses
  carry the request id; backend events are asynchronous frames with `seq`
- state-changing UI commands are processed in FIFO order by the backend main
  loop while long jobs (searches, folder sizing, transfers, PTY streams,
  previews) run in background workers/threads where needed
- the same Blood executable also supports module-worker compatibility
  (`sucuri-worker <module>`), used by protocol/conformance probes and external
  clients; the Go compatibility backend exposes matching bridge and worker
  sidecars (`sucuri-bridge-go`/`sucuri-worker-go`)

`contracts/protocol_v1.schema.json` defines the wire format. Paths (POSIX,
Windows drive/UNC, virtual URIs) round-trip unchanged. Error codes are stable.
Both backends are maintained in this repository: Blood under `backend/blood/`
(default) and the original Go implementation under `backend/go/` (compatibility
sidecars plus `appservice` API).

## Protocol v1 framing and controls

`contracts/protocol_v1.schema.json` defines the wire format:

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

This is the active transport for `sucuri-bridge` (Blood default, Go
compatibility sidecar) and `sucuri-worker` module-worker mode of the Blood
executable (and the Go compatibility worker).

