# Sucuri backend (Goose, POSIX)

Multi-module backend sidecar for Sucuri, implemented in Goose. One
binary serves every module: it is launched as
`sucuri-worker <module>` (`fs`, `config`, `session`, `transfer`,
`pty`, `search`, `sizer`, `archive`, `hash`, `watch`, `system`,
`thumb`) and speaks **Sucuri Protocol v1** — length-prefixed JSON
frames (4-byte big-endian length) over stdin/stdout, with the
`protocol.hello` handshake required before any module method.
The normative contract lives in [`../../contracts/`](../../contracts/).

The core (`libsucuri_core`) spawns one worker process per module
on demand (a small pool for `thumb`/`hash`/`archive`), pipelines
requests, and routes streaming events (`transfer.*`, `pty.*`,
`search.*`, `sizer.*`, `watch.event`) back to the front end.

Build (pinned toolchain, offline):

```
scripts/build_backend.sh        # from the repo root -> build/backend/goose/sucuri-worker
```

The build spec in `sucuri.build` compiles `shim/sucuri_shim.c`
(stat/statvfs/pty/watch/exec helpers) and links `m`, `pthread`,
`dl`, `dbus-1`. This backend targets POSIX systems; other
platforms use an alternative worker implementing the same
Protocol v1 JSON contract (see the repository README).

Run (normally spawned by the core, not by hand):

```
./sucuri-worker fs
```

## Notes

- Wire timestamps are epoch **milliseconds**; `mode` is the
  `-rw-r--r--` string form; `system.list_actions` wraps as
  `{"actions": [...]}`, `system.mountable` as `{"devices": [...]}`.
- Bookmarks are read from and synced to the GTK bookmarks file
  (`$XDG_CONFIG_HOME/gtk-3.0/bookmarks`), preserving foreign lines
  and tracking synced paths in `bookmarks-synced.txt`; a local
  `bookmarks.json` mirror is kept in the sucuri config dir.
- `system.drives` reports mounted filesystems (from `lsblk`) with
  real free/total bytes from `statvfs`, cached for 5 seconds.
- `archive.create`/`archive.extract` accept
  `{dest_dir, name, format, srcs, passphrase}` /
  `{archive, dest_dir, passphrase}` and return `{"path": ...}`.
- `config.list_themes` returns user themes from
  `<config_dir>/themes/*.json`; `config.import_theme` validates the
  theme id as a plain file name before writing.
- `test_*.goose` (+ `test_*.build`) at this directory root are the
  standalone module tests (kept here because Goose resolves imports
  relative to the file). Top-level `tests/` holds the cross-component
  Protocol/UI/core tests instead. Run module tests with an isolated fake
  home (for example `HOME=$(mktemp -d) goose run test_fs.goose`) so the
  config/metadata tests never touch the user's real `~/.config/sucuri`.
