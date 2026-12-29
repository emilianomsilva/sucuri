# Repository split: Go/C Sucuri and `ugly-ducling`

The legacy Qt 6 + Goose implementation was moved out of this repository into a
new archived repository:

- **Legacy archive:** https://github.com/emilianomsilva/ugly-ducling
- **Provenance:** snapshot of Sucuri commit `280dd32` (2026-12-22), reset to a
  fresh initial commit with no shared history
- **Purpose:** archive of the former Qt 6 frontend and Goose backend; no active
  development and only Qt+Goose is documented/buildable there

## Moved to `ugly-ducling`

- `frontend/qt/` — Qt 6 Widgets C++20 frontend and tests
- `backend/goose/` — Goose backend, tests and entry point
- `contracts/include/`, `contracts/actions.hpp` — Qt C ABI/action headers
- `assets/fonts/`, `tools/gen_assets.py`, `tools/data/builtin_themes.json`,
  `tools/data/locales.json`
- `scripts/build_backend.sh`, `tools/benchmark_frontends.py`, `BENCHMARKS.md`
- Qt-only build/test instructions and legacy copy of the contract schema

## Kept in this repository (Go/C/LVGL frontend + Blood and Go backends)

- `backend/blood/` — default Blood backend workspace (bridge + module-worker
  mode, protocol, store, fs/system/search/sizer/watch/transfer/PTY/archive/preview)
- `backend/go/` — maintained Go compatibility backend sidecars and original
  module/store implementation
- `frontend/lvgl/` — JSON UI, committed generated C, Go app and C runtime
- `assets/emojis.json`, `assets/icons/`, `assets/sucuri_{light,dark}.svg`
- `tools/regen_ui.sh`, `tools/render_lvgl_assets.py`,
  `tools/render_app_icons.py`, shared `tools/data/{icons,emojis}.json`
- `contracts/protocol_v1.schema.json`, `contracts/README.md`
- protocol tests, build/install/release scripts and `.github/workflows/`

## Qt+Go note

The Qt+Go path depended on `sucuri-worker` from this repository. It is not part
of the archived standalone snapshot; see `ugly-ducling/BUILDING.md`.
