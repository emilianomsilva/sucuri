# Sucuri — Qt 6 + Goose

Multi-pane file navigator for Linux. The interface is a Qt 6 Widgets
C++20 library (`libsucuri_ui.so`) behind a plain C ABI
([`include/sucuri_ui.h`](include/sucuri_ui.h)). All backend work is
done by workers speaking **Sucuri Protocol v1** — length-prefixed
JSON frames over stdio, one persistent worker process per module
(see [`contract/`](contract/)). The application executable
(`sucuri`) links the UI library and `libsucuri_core.so` in-process:
the core owns the workers, the protocol client threads, the wire
dialect normalization, caches and event coalescing.

## Features

- Multi-pane browsing with tabs, list/grid/details/columns/tree views,
  zoom, hidden files, bookmarks and mounted drives.
- Typical embedded file-type icons (PDF, Office, archives, images,
  video, audio, code, Markdown, text, fonts, discs, databases) plus
  selectable monochrome/colored icon packs and per-path overrides.
- Emoji badges on files and folders (backend search across all emoji
  categories, quick picker in Properties, and bottom-right badge).
- Preview for images (including SVG/TIFF/ICO/AVIF/HEIC/JXL), PDF
  (page navigation and text), video posters and media metadata, audio
  metadata, office text, archives, text and Markdown.
- Minimal bar and ribbon toolbars, command palette, sidebar, finder and
  recursive search, folder sizer, transfers with conflict resolution,
  integrated PTY terminal, batch rename and archive/compress/extract.
- Settings, themes, i18n (en-US/pt-BR), session/window persistence and
  a bug-only diagnostics log (`$XDG_DATA_HOME/sucuri/error.log`).

## Repository layout

```
CMakeLists.txt          targets: sucuri_ui, sucuri_core, sucuri; install rules
include/
  sucuri_ui.h           C ABI: hosts push data/events into a UI
  sucuri_core.h         C ABI: any front drives the backend via the core
contract/               language/OS-agnostic contracts
  protocol_v1.schema.json  wire schema (envelopes, modules, errors)
  actions.hpp           UI -> core action identifiers
  README.md             framing, path and stdio rules
src/                    Qt Widgets UI library (libsucuri_ui)
  app/ chrome/ core/ dialogs/ explorer/ layout/ widgets/
  ffi/                  sucuri_ui.h implementation
  generated/            generated static tables (tools/data -> gen_assets.py)
core/                   libsucuri_core: protocol client (threaded,
                        pipelined), backend gateway/pool, dialect
                        normalization, AppHost orchestration, C ABI
app/                    thin native front: main.cpp wiring only
backend/
  goose/                Goose backend worker (POSIX): sucuri.goose,
                        config/transfer/metadata, domain/, fs/, shim/,
                        and standalone test_*.goose (+ .build) module tests
assets/                 fonts (Inter, JetBrains Mono), emojis.json and app icons
tools/                  asset generator (gen_assets.py), data/, protocol benchmark
scripts/                build_backend.sh, install.sh
tests/                  cross-component tests: FFI smoke, core dialect,
                        Protocol v1 backend probe
build/                  CMake build dir (generated; holds backend worker)
```

## Requirements

- CMake ≥ 3.20, a C++20 compiler, Qt 6 Widgets/Core/Gui
  (`qt6-base-dev` on Debian/Ubuntu); Qt6 Svg is used when available.
- Goose `2026.6` (pinned; override with `GOOSE_EXPECTED_VERSION`)
  for the POSIX backend.
- python3 only to regenerate asset headers and run the protocol
  probe/benchmark (not needed to build).
- Optional command-line tools used by backend features when present:
  Poppler (`pdftoppm`/`pdftotext`), `ffmpeg`/`ffprobe`, `zip`/`unzip`/
  `tar`/`7z`, `lsblk`/`gio`/`udisksctl`, ImageMagick/Inkscape.

## Build

```
scripts/build_backend.sh                                # -> build/backend/goose/sucuri-worker
cmake -S . -B build -DCMAKE_BUILD_TYPE=Release
cmake --build build -j"$(nproc)"
ctest --test-dir build                                  # FFI smoke + dialect + protocol probe
python3 tools/bench_protocol.py                         # latency/throughput numbers
```

Goose-specific standalone module tests stay in `backend/goose/`
because Goose resolves imports relative to the source file. They can
be typechecked with `goose check test_*.goose` and run in isolation:

```
cd backend/goose
HOME=$(mktemp -d) goose run test_fs.goose
```

Running them with a temporary `HOME` keeps config/metadata tests away
from the real `~/.config/sucuri`.

## Install (current user)

```
scripts/install.sh
```

Installs `sucuri`, `libsucuri_ui.so`, `libsucuri_core.so` and the
Goose worker to `~/.local/lib/sucuri-qt/`, a launcher at
`~/.local/bin/sucuri`, the `.desktop` entry and icons. Assets are
referenced in place under this checkout; rebuilding the backend
(`scripts/build_backend.sh`) and reinstalling updates the worker.
`cmake --install build` also works on any platform (the worker is
installed next to the executable when present in the build tree).
`scripts/install.sh --uninstall` removes launcher and libraries
(user data is kept).

## Run

```
~/.local/bin/sucuri [PATH...]
build/sucuri [PATH...]                # from the build tree
```

Options: `-s/--select FILE` (open and select), `-w/--new-window`,
`-q/--quit`, `-h/--help`, `--version`, `--` separator. Environment:
`SUCURI_WORKER` (worker binary; default resolved next to the
executable, then `backend/goose/` in the tree), `SUCURI_ASSETS_DIR`
(fonts/icons directory, default `<repo>/assets`).

## Architecture and contracts

- **Front ↔ core**: `sucuri_core.h` — plain C ABI (fixed-width
  types, opaque handles, UTF-8, `abi_version`/`struct_size`
  versioning). Any language with an FFI can drive the backend
  through it; the Qt UI is driven through `sucuri_ui.h` the same
  way. A thin C++ wrapper header may be added for convenience but
  is never the contract.
- **Core ↔ backend**: Sucuri Protocol v1 JSON
  (`contract/protocol_v1.schema.json`): `[uint32 BE len][JSON]`,
  `protocol.hello` negotiation with capabilities, pipelined
  requests (up to 32 in flight), streaming events, cancellation.
  One Goose binary serves thirteen modules (`fs`, `config`,
  `session`, `system`, `transfer`, `pty`, `search`, `sizer`,
  `watch`, `archive`, `hash`, `thumb`, `pdf`). Modules/features the
  backend cannot support degrade gracefully.
- **Front/UI libraries**: the UI and core are separate shared
  libraries with C ABIs, so the same backend and core can be driven
  from another front end without touching the Qt widgets.

## Windows readiness

The contracts are OS-agnostic by design: UTF-8 paths for POSIX,
Windows (`C:\...`) and UNC forms, binary-mode stdio, plain C ABIs
with `__declspec` exports. The remaining POSIX-only piece is the
Goose shim; the Windows build uses an **alternative backend**
implementing the same Protocol v1 JSON (selected automatically by
the core per OS/config via `SUCURI_WORKER`), with no changes to the
front or the core.

## User data (XDG)

- `$XDG_CONFIG_HOME/sucuri/settings.json` — settings (schema v1,
  55+ fields; live auto-save from the settings modal)
- `$XDG_CONFIG_HOME/sucuri/session.json`, `window.json`, `run.marker`
- `$XDG_CONFIG_HOME/sucuri/themes/*.json` — user themes
- `$XDG_CONFIG_HOME/gtk-3.0/bookmarks` (+ `bookmarks-synced.txt`
  sidecar) — sidebar bookmarks
- `$XDG_CONFIG_HOME/sucuri/metadata-kv.json` — emoji/emblem/folder
  view metadata; Goose also keeps JSON metadata mirrors here
- `$XDG_DATA_HOME/sucuri/error.log` — bug-only diagnostics
- `$XDG_CACHE_HOME/sucuri/` — thumbnail caches

## Themes

Eight built-in themes (Catppuccin Mocha/Latte, Nord, Dracula,
Tokyo Night, Gruvbox, Solarized Light, Rosé Pine) are defined by
the 18-token JSON in `tools/data/builtin_themes.json`, embedded at
generation time (`src/generated/themes_data.hpp` via
`python3 tools/gen_assets.py`). Drop a same-shaped
`~/.config/sucuri/themes/<id>.json` or import one from Settings to
add a theme without rebuilding. Token colors are SEC-13 sanitized
before QSS generation.

## Development

- Regenerate static tables after editing `tools/data/*.json`:
  `python3 tools/gen_assets.py`.
- Tests: `ctest --test-dir build` — C FFI ABI smoke test, core
  dialect unit test (timestamps, mode strings, entry conversion,
  alias normalization), and a live probe of the backend worker
  (canonical wire shapes, pipelined frames, archive params).
- Benchmarks: `python3 tools/bench_protocol.py [worker] [dir]`.
- Threading: worker I/O and JSON decoding run on per-worker
  threads inside the core; results are delivered to the UI through
  the thread-safe `sucuri_ui_*` push functions. Request bursts are
  pipelined (16 in flight per worker, pooled workers for
  `thumb`/`hash`/`archive`), and frequent events are coalesced in
  the core before reaching the UI.
