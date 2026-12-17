# Sucuri contracts

Language- and OS-agnostic contracts shared by the UI, the core host
and every backend worker. Nothing in this directory depends on a
specific programming language or operating system.

## Protocol v1 (`protocol_v1.schema.json`)

The wire contract between `libsucuri_core` and backend workers:

- **Framing**: `[uint32 big-endian payload_len][JSON UTF-8 payload]`,
  `1 <= payload_len <= 16777216`. No delimiters, no BOM.
- **Envelopes**: `request` (`type`, non-empty string `id`, `method`,
  `params`), `response` (`id`, `result`), `event` (`event`, monotonic
  `seq`, optional `job_id`/`stream_id`, `params`) and `error`
  (`id`/`job_id`, `error{code,message,retryable,details?}`).
- **Names**: method/event names match
  `^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$` (snake_case segments only).
- **Control**: `protocol.hello` (`{"protocol_version": 1}`) must
  complete before any module method; `protocol.cancel`
  (`{"target": id}`), `protocol.flow`
  (`{"stream_id": ..., "credits": n}`) and `protocol.shutdown`.
- **Errors**: the 14 stable codes in the schema. `id` values are
  strings on the wire even when a job id is numeric.
- **Paths**: UTF-8. POSIX absolute (`/...`), Windows absolute
  (`C:\...`) and UNC (`\\host\share`) paths must round-trip
  unchanged; virtual URIs (`trash://`, `starred://`, `recent://`,
  `bookmarks://`, GVfs schemes) are passed through opaquely.
- **Timestamps**: epoch milliseconds (`int64`) unless a method
  contract states otherwise.
- **Stdio**: binary mode on every OS (no text-mode translation, no
  CRLF munging, no `Ctrl-Z` EOF semantics). Workers must flush
  after every frame and tolerate pipelined frames.
- **Transports**: stdio today; the same framing works unchanged
  over a Unix domain socket or a Windows named pipe. The core
  chooses the transport; backends only implement framing.

`protocol.hello` results advertise `module`, `backend`,
`capabilities` (method list, streaming/cancellation flags) and
`limits`. The core degrades features whose capability is absent
instead of failing.

## UI actions (`actions.hpp`)

Action ids emitted by the UI and consumed by the core
(`sucuri_ui` callbacks → `sucuri_core_action`). Centralized here so
front and core cannot drift apart on spelling.

## C ABIs (`include/`)

- `sucuri_ui.h` — UI library ABI (hosts push data/events into a UI).
- `sucuri_core.h` — core ABI (any front drives the backend through
  the core). Both are plain C: fixed-width integer types, opaque
  handles, `abi_version` + `struct_size` versioning, UTF-8 strings.
  Any language with an FFI (C, C++, Rust, Python ctypes, C# P/Invoke,
  Go cgo) can consume them on Linux, macOS and Windows.
