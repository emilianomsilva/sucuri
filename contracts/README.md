# Sucuri contracts

OS- and language-agnostic protocol definitions kept for compatibility and
external integrations.

## Primary integration: backend sidecar process

The Sucuri Go/C/LVGL frontend launches a backend `sucuri-bridge` executable and
speaks Protocol v1 JSON over stdio. Blood is the default backend; the
maintained Go compatibility sidecar is selected with `SUCURI_BACKEND=go`. The
Blood binary also serves `sucuri-worker <module>` module-worker mode for
external/conformance clients.

## Protocol v1 (`protocol_v1.schema.json`)

Used by `sucuri-bridge` (`SUCURI_BRIDGE`/`--bridge PATH`) and `sucuri-worker`.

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

See `docs/PROTOCOL.md` for transport details.

## Former Qt C ABI

The legacy `sucuri_ui.h`, `sucuri_core.h`, `actions.hpp` and Qt implementation
were archived in <https://github.com/emilianomsilva/ugly-ducling>.
