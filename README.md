# Sucuri — Qt + Goose, Qt + Go, and JSON-generated LVGL sidecar

Multi-pane file navigator for Linux. The repository keeps three clearly
separated implementations sharing **Sucuri Protocol v1**
(`[uint32 BE length][UTF-8 JSON]` frames over stdio, see
[`contracts/`](contracts/)):

- **Legacy Qt + Goose**: the original committed Qt 6 Widgets C++20 frontend
  (`frontend/qt/`) and the Goose backend (`backend/goose/`). Goose code is
  kept intact and buildable; it is never deleted or rewritten.
- **Qt + Go (Goose retirement path)**: the same Qt frontend driven by the Go
  backend workers in `backend/go/` (`sucuri-worker`) instead of Goose.
- **LVGL sidecar (Go + C only)**: `frontend/lvgl/` is a Qt-free, C++-free
  frontend. Its entire UI is declared in pure JSON under
  `frontend/lvgl/ui/` and compiled externally to LVGL C in
  `frontend/lvgl/generated/` (committed). The runtime is Go application logic
  plus minimal C glue and the generated C/LVGL code. It talks to the
  UI-neutral `sucuri-bridge` sidecar.

Sucuri code does not know or depend on the JSON→LVGL generator: the generated
C is received as source and compiled with LVGL. Regenerating it is an optional
developer step (`tools/regen_ui.sh`, `UI_CODEGEN=/path/to/generator`).

## Repository layout

```text
contracts/                    language/OS-agnostic contracts
  protocol_v1.schema.json     Sucuri Protocol v1 wire schema
  actions.hpp                 UI -> core action identifiers
  include/sucuri_ui.h         C ABI for the Qt UI library
  include/sucuri_core.h       C ABI for the Qt core library
backend/
  goose/                      committed Goose worker (untouched, buildable)
  go/                         Go worker + UI-neutral bridge (Protocol v1)
    cmd/sucuri-worker/        module worker used by Qt+Go
    cmd/sucuri-bridge/        bridge used by the LVGL sidecar
    internal/                 protocol, store, backend modules, bridge
frontend/
  qt/                         Qt 6 Widgets C++20 frontend + libsucuri_core
    app/ core/ src/ tests/
  lvgl/                       Go + C(LVGL) sidecar — no C++
    ui/                       pure-JSON UI sources (screens, overlays, styles,
                              components, templates, themes, i18n, fonts)
    generated/                committed C output received from the generator
    go/                       Go application via cgo (bridge, state, events)
    c/                        minimal C glue: SDL2/LVGL bootstrap + event filter
    lv_conf.h                 LVGL v9.6.1 configuration
assets/                       shared fonts, icons, emoji tables
tools/                        asset/data tools, JSON→LVGL regeneration wrapper
scripts/                      backend/sidecar install and build scripts
tests/                        cross-component protocol and bridge probes
CMakeLists.txt                builds Qt frontend (if Qt6 available) + LVGL C lib + Go sidecar
```

## Features

- Multi-pane browsing with splits (side-by-side or stacked, restored from the
  session layout), tabs, list/grid/details/columns/tree views, zoom, hidden
  files, bookmarks and mounted/mountable drives.
- Full keyboard, mouse and touchscreen operation: keyboard focus traversal,
  inline text editing (select-all/copy/cut/paste), file-list arrow/range
  navigation and typeahead, keyboard-navigable context/command menus, complete
  configurable shortcut keymap, menu-bar and mouse-wheel scrolling, mouse
  back/forward buttons, and SDL finger touch events with long-press menus.
- Session/state persistence on close: split layout and ratios, active pane,
  per-pane colors/themes/tints, each pane/tab path, view mode, sort order,
  selection and history, ribbon/minimal toolbar mode and active ribbon tab,
  sidebar/preview/search/finder/transfers/terminal panel visibility, sidebar
  and preview widths, sidebar section state, global theme, and window
  geometry.
- Anchored choices/menus that open below the button or pressed row, refined
  icon rendering from full Lucide vector outlines, standardized 2px spacing
  scale and reduced corner radii.
- Sidebar virtual locations: Places, Bookmarks and Drives.
- Typical embedded multicolor file-type icons (shared SVG sources rendered to
  PNG for the LVGL sidecar), exact Lucide geometry/theme tokens, previews,
  search, folder sizing, transfers, terminal, archives, batch rename, settings
  and i18n (en-US/pt-BR) in the Qt frontend; the LVGL sidecar uses the same Go
  backend protocols for navigation, tabs, split panes, sidebar, hidden files,
  templates, search, global finder, folder sizes, previews, thumbnails,
  transfers/conflicts, terminal PTY input/resize/close, archives, batch rename,
  select-matching, move/copy, run-program/open-with, column chooser, user
  scripts, window state, settings and prompts/overlays.

## Requirements

- CMake ≥ 3.20, C11 compiler, Go ≥ 1.22.
- SDL2 development headers (`libsdl2-dev`).
- LVGL v9.6.1 source tree (`SUCURI_LVGL_DIR=/path/to/lvgl`).
- Optional Qt 6 Widgets/Core/Gui development packages for the Qt frontend
  (`-DSUCURI_BUILD_QT=OFF` skips it).
- Goose `2026.6` only if building the legacy Goose worker.
- Optional backend CLI tools when present: Poppler, ffmpeg/ffprobe,
  zip/unzip/tar/7z, lsblk/gio/udisksctl/findmnt, ImageMagick/rsvg-convert.

## Build

Go backend and bridge:

```sh
scripts/build_go_backend.sh       # -> build/backend/go/{sucuri-worker,sucuri-bridge}
```

LVGL sidecar (Go + C only; Qt not required):

```sh
SUCURI_LVGL_DIR=/path/to/lvgl \
  SUCURI_BUILD_QT=OFF cmake -S . -B build -DCMAKE_BUILD_TYPE=Release
cmake --build build -j"$(nproc)"  # builds LVGL library, generated C, and build/sucuri-lvgl
./build/sucuri-lvgl [PATH]
```

Or directly:

```sh
SUCURI_LVGL_DIR=/path/to/lvgl scripts/build_lvgl_sidecar.sh
```

Qt + Go (and legacy Qt + Goose co-existence):

```sh
cmake -S . -B build -DCMAKE_BUILD_TYPE=Release
cmake --build build -j"$(nproc)"
scripts/install.sh --skip-build
```

Legacy Goose worker (unchanged path):

```sh
GOOSE_EXPECTED_VERSION=2026.6 scripts/build_backend.sh
# -> build/backend/goose/sucuri-worker
```

## JSON UI and code generation

- All LVGL UI lives in JSON under `frontend/lvgl/ui/`:
  `app.json`, `screens/`, `overlays/`, `styles/`, `components/`,
  `templates/`, `themes/`, `i18n/`, `fonts/`, `assets/`.
- Multicolor file-type and app-icon PNG assets under
  `frontend/lvgl/ui/assets/` are produced from the canonical Qt SVG sources
  (`tools/data/icons.json`, `assets/sucuri_{dark,light}.svg`) by
  `python3 tools/render_lvgl_assets.py`. The 64 px window icon assets and the
  multi-size desktop icon set under `assets/icons/` are generated by
  `python3 tools/render_app_icons.py`.
- Dynamic lists and panes use `templates` (`pane_leaf` with embedded tabs,
  address bar, views and status bar; `split_row`/`split_col` split hosts;
  `file_row`, `tab_item`, `breadcrumb_seg`, `sidebar_item`,
  `sidebar_tree_item`, `action_row`, `emoji_cell`, `grid_item`, `tree_row`,
  `column_panel`, `column_entry`, `menu_group`) so even runtime rows/tabs/
  breadcrumbs/sidebar entries/menus/grid cards/Miller columns/emoji cells and
  split panes are generated from JSON widget trees, never hand-built in Go or
  C.
- The sidecar implements list/details/grid/columns/tree views, thumbnails and
  image/text/markdown/PDF/metadata previews (including poster frames), pane
  appearance overlay (accent swatches, tint slider, theme dropdown), settings
  screen controls, ANSI-colored terminal output, dialog permission grid,
  emoji picker and archive format/password validation from the same JSON
  subjects/templates.
- `frontend/lvgl/generated/` contains only the received LVGL C (`ui_lvgl.{c,h}`,
  `ui_icons.{c,h}`, `ui_fonts.{c,h}`, `ui_assets.{c,h}`). Never edit it by
  hand.
- Regenerate after editing JSON:

```sh
UI_CODEGEN=/path/to/json-to-lvgl-generator tools/regen_ui.sh
UI_CODEGEN=/path/to/generator tools/regen_ui.sh --check
```

- `frontend/lvgl/go/` contains the sidecar application. It calls generated C
  `ui_template_*`/`ui_*_lookup`/overlay APIs and `ui_get_subject_by_name`;
  `frontend/lvgl/c/runtime.c` only bootstraps SDL/LVGL, forwards SDL text/key/
  mouse/touch/wheel events, sets the SDL window icon from the generated icon
  asset, and provides small generic helpers (focus traversal, text caret/
  selection, scrolling, PNG descriptors, asset/icon/subject colors, slider/
  spinbox/window state, object sizing). The sidecar build target contains no
  C++ sources. UI semantics (focus, editing, menus, selection) stay in Go and
  the UI widgets remain generated from JSON.
- `scripts/install.sh` installs launchers, desktop entries with `Icon=sucuri`,
  light/dark PNG icons at 16–1024 px plus SVGs in freedesktop `hicolor` (both
  `~/.local/share/icons` and legacy `~/.icons`), pixmap fallbacks, and refreshes
  icon/desktop/KDE caches so the icon appears on LXQt, KDE Plasma, GNOME,
  XFCE, MATE, Cinnamon, Budgie and other X11/Wayland desktops. The LVGL
  window also publishes `_NET_WM_ICON` via `SDL_SetWindowIcon`.
- Benchmark LVGL vs Qt+Go/Qt+Goose build time, binary size, RSS/PSS and
  feature latency with [`tools/benchmark_frontends.py`](tools/benchmark_frontends.py);
  recorded numbers and methodology are in [`BENCHMARKS.md`](BENCHMARKS.md).
- `frontend/lvgl/go_build.cmake` stamps the Go build with the hash of the
  linked C UI archive so regenerated C/font/icon assets always relink. The
  build still never invokes the JSON→LVGL generator.

## Tests

```sh
ctest --test-dir build --output-on-failure
```

Includes Go backend unit tests, protocol/bridge probes, LVGL sidecar Go+C
wiring test (`frontend/lvgl/go`), and, when Qt dev packages are present, Qt
FFI/core/UI wiring tests. `ui_json_sync` runs when `UI_CODEGEN` points to the
generator.

## Architecture contracts

- **Front ↔ backend**: Sucuri Protocol v1 JSON frames; module workers served
  by `backend/go/cmd/sucuri-worker` or legacy `backend/goose/`.
- **Qt frontend**: `libsucuri_ui.so` behind `contracts/include/sucuri_ui.h`,
  `libsucuri_core.so` behind `contracts/include/sucuri_core.h`.
- **LVGL sidecar ↔ bridge**: `sucuri-bridge` exposes `ui.*` commands and
  `bridge.*` events over the same framing; no Qt or C++ dependency.
- **LVGL sidecar ↔ UI**: generated C handles/templates/overlays from JSON;
  minimal C runtime glue; Go application logic.

## Legacy details

- Legacy Qt + Goose trees remain in `frontend/qt/` and `backend/goose/`; the
  original Goose build script is `scripts/build_backend.sh`.
- `tools/gen_assets.py` writes Qt static tables to
  `frontend/qt/src/generated/`.
