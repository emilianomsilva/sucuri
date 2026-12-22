# Sucuri contracts

OS- and language-agnostic protocol definitions kept for compatibility and
external integrations.

## Primary integration: in-process Go API

The Sucuri Go/C app links `backend/go/appservice` directly. No IPC framing or
JSON serialization is used on the default path; events flow over a Go channel.

## Protocol v1 (`protocol_v1.schema.json`) — optional compatibility bridge

Used by the optional `sucuri-bridge` process (`SUCURI_BRIDGE`/`--bridge PATH`)
and by `sucuri-worker` for external or archived Qt+Go clients.

- **Framing**: `[uint32 big-endian payload_len][JSON UTF-8 payload]`,
  `1 <= payload_len <= 16777216`. No delimiters, no BOM.
- **Envelopes**: `request` (`type`, non-empty string `id`, `method`, `params`),
  `response` (`id`, `result`), `event` (`event`, monotonic `seq`, optional
  `job_id`/`stream_id`, `params`) and `error` (`id`/`job_id`,
  `error{code,message,retryable,details?}`).
- **Names**: method/event names match `^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$`.
- **Control**: `protocol.hello` (`{"protocol_version": 1}`) must complete
  before any module method; `protocol.cancel`, `protocol.flow` and
  `protocol.shutdown`.
- **Errors**: stable codes in the schema; IDs are strings on the wire even for
  numeric job IDs.
- **Paths**: UTF-8; POSIX absolute, Windows absolute (`C:\...`) and UNC
  (`\\host\share`) paths round-trip unchanged; virtual URIs pass through
  opaquely.
- **Timestamps**: epoch milliseconds (`int64`) unless stated otherwise.
- **Stdio**: binary mode on every OS; flush after every frame; tolerate
  pipelined frames.

See `docs/PROTOCOL.md` for the recommendation: in-process Go first; if a
future out-of-process contract is needed, prefer typed Protobuf or
MessagePack/CBOR with separate binary frames for large payloads.

## Former Qt C ABI

The legacy `sucuri_ui.h`, `sucuri_core.h`, `actions.hpp` and Qt implementation
were archived in <https://github.com/emilianomsilva/ugly-ducling>.
