# Sucuri

Sucuri is a multi-pane file navigator written in **Go + C** with an LVGL UI
generated from pure-JSON UI sources. The Go application owns navigation,
input, settings, state persistence and backend services; C provides only the
SDL2/LVGL runtime glue and the JSON-generated LVGL widgets.

## Repository split

The legacy Qt 6 + Goose implementation was extracted into the archived
repository **[emilianomsilva/ugly-ducling](https://github.com/emilianomsilva/ugly-ducling)**
(initial commit snapshot, no history). This repository intentionally contains
only the Go/C application and its supporting assets, tools and docs.

- Legacy archive: <https://github.com/emilianomsilva/ugly-ducling>
- Split inventory and provenance: [`docs/REPO_SPLIT.md`](docs/REPO_SPLIT.md)

## Features

- Multi-pane browsing with splits, tabs, list/details/grid/columns/tree views
- Full keyboard operation with configurable shortcuts, focus traversal,
  inline text editing, clipboard, menu navigation and typeahead
- Ctrl+click selection toggle across list, grid, tree and columns views
- Hover tooltips for every button (explicit accessible labels with translated
  visible-label fallback)
- Sidebar places/bookmarks/drives, hidden files, previews, thumbnails,
  search/global finder, folder sizes, watchers, transfers/conflicts, archive
  tools, batch rename, properties, emoji picker, settings and i18n
- Cohesive 3D-style icons for every file type and icon pack, plus a 12-theme
  palette set with refined contrast and additional One Dark, Kanagawa,
  GitHub Light and Gruvbox Light choices
- Per-pane and per-tab accent, tint and named-theme overrides, with tab theme
  actions in the tab context menu and a shared target-aware color picker
- Session and window state persistence (splits, tabs, paths, views, selection,
  per-pane/per-tab appearance, panels, widths, toolbar mode, theme)
- Linux desktop integration (dedicated launcher, desktop entry, hicolor/pixmap
  icons, SDL window icon)
- In-process Go backend service by default; Protocol v1 JSON over stdio remains
  available as an optional compatibility bridge (`sucuri-bridge` / `SUCURI_BRIDGE`)
- Linux x86_64 and Windows x86_64 CI builds/releases via GitHub Actions

## Requirements

- CMake ≥ 3.20, C11 compiler, Go ≥ 1.22
- SDL2 development headers (`libsdl2-dev` on Debian/Ubuntu, `SDL2` on MSYS2)
- LVGL v9.6.1 source tree (`-DLVGL_SOURCE_DIR=/path/to/lvgl` or
  `LVGL_SOURCE_DIR=/path/to/lvgl`). The UI generator is **not** needed to build:
  generated C is committed under `frontend/lvgl/generated/`.
- Optional runtime CLI tools for some features: Poppler, ffmpeg/ffprobe, tar,
  7z, ImageMagick/rsvg-convert

## Build

### Linux

```sh
scripts/build_go_backend.sh
LVGL_SOURCE_DIR=/path/to/lvgl \
  cmake -S . -B build -G Ninja -DCMAKE_BUILD_TYPE=Release
cmake --build build --target sucuri_app -j"$(nproc)"
./build/sucuri [PATH]
```

Or directly:

```sh
LVGL_SOURCE_DIR=/path/to/lvgl scripts/build_lvgl_sidecar.sh
```

Install for the current user (launcher, icons, desktop entry):

```sh
scripts/install.sh --skip-build
```

### Windows

Use MSYS2 MINGW64 with GCC, CMake, Ninja, pkg-config, SDL2 and Go; see
[`docs/WINDOWS.md`](docs/WINDOWS.md). CI builds the portable zip on every
push via [`.github/workflows/release.yml`](.github/workflows/release.yml).

### Tests

```sh
ctest --test-dir build --output-on-failure
```

The suite covers Go backend unit tests, Protocol v1 backend/bridge probes, the
LVGL sidecar Go/C wiring tests, and optional JSON UI sync when `UI_CODEGEN`
points to a generator.

## Architecture

- `backend/go/` — Go backend modules, store, bridge and in-process `appservice`
- `frontend/lvgl/ui/` — canonical JSON UI sources (screens, overlays, styles,
  templates, themes, fonts, assets, translations)
- `frontend/lvgl/generated/` — committed C output from the external
  JSON→LVGL generator
- `frontend/lvgl/go/` — Go application linked via cgo to the C UI
- `frontend/lvgl/c/` — minimal SDL2/LVGL runtime glue
- `contracts/` — Protocol v1 schema and compatibility notes
- `scripts/` — build, install, release packaging/installer scripts
- `tools/` — UI regeneration wrapper and LVGL asset/icon renderers

See [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) and
[`docs/PROTOCOL.md`](docs/PROTOCOL.md). Development status and known platform
gaps are tracked in [`docs/STATUS.md`](docs/STATUS.md).

## UI JSON and generation

All LVGL UI lives in JSON under `frontend/lvgl/ui/`; generated C is never
edited by hand. Regenerate after JSON changes:

```sh
UI_CODEGEN=/path/to/json-to-lvgl-generator tools/regen_ui.sh
UI_CODEGEN=/path/to/json-to-lvgl-generator tools/regen_ui.sh --check
```

## Releases

GitHub Actions builds Linux and Windows archives on pushes/tags and publishes
them to releases. Stable download links and install commands are documented in
[`docs/RELEASES.md`](docs/RELEASES.md).
