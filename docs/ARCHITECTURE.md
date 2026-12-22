# Architecture

Sucuri is a single Go + C desktop application. No C++ or Qt code lives in this
repository.

```text
frontend/lvgl/ui/*.json  (pure UI source)
        |
        | external Shapeshifter generator (developer/CI optional)
        v
frontend/lvgl/generated/*.c/.h  (committed)
        |
frontend/lvgl/c/runtime.c       (SDL2/LVGL glue, generic helpers)
        |
frontend/lvgl/go                (application logic, cgo -> C UI)
        |
        | in-process Go call (default)
        v
backend/go/appservice -> backend/go/internal/bridge -> backend/go/internal/backend
```

## Components

- **UI (`frontend/lvgl/ui/`)**: JSON screens, overlays, templates, styles,
  themes, translations, fonts, icons and assets. `app.json` imports all screen
  and overlay documents.
- **Generated C (`frontend/lvgl/generated/`)**: committed output of the
  external JSON→LVGL generator. Builds never invoke the generator.
- **C runtime (`frontend/lvgl/c/`)**: SDL2 window/events, event filter,
  touch/wheel forwarding, window icon, LVGL helpers and no application UI.
- **Go UI app (`frontend/lvgl/go/`)**: navigation, tabs, splits, views,
  shortcuts, text editing, mouse/touch semantics, settings, overlays, state
  persistence, tooltips and bridge glue. Mouse events include SDL modifier
  state so Ctrl+click toggles selection.
- **In-process backend (`backend/go/appservice`)**: primary integration. Creates
  one bridge instance in the same process and delivers events directly to a
  buffered channel; no pipe, framing or JSON round-trip for the application.
- **Optional compatibility bridge (`backend/go/cmd/sucuri-bridge`)**: exposes
  the same bridge over Protocol v1 length-prefixed JSON on stdio when
  `SUCURI_BRIDGE` or `--bridge PATH` is used explicitly. Used by protocol tests
  and external integrations.
- **Worker (`backend/go/cmd/sucuri-worker`)**: module worker speaking Protocol
  v1 for the legacy Qt+Go path archived in `ugly-ducling`.
- **Store/backend (`backend/go/internal/`)**: XDG/platform state, fs mutations,
  virtual locations, search/sizer/watch, transfers, PTY, archives, hashing,
  thumbnails/PDF and system integration.

## State

Settings, session layout and window state are written by the backend store on
`ui.close` and on changes. State roots use `XDG_*` on Unix and `%APPDATA%` /
`%LOCALAPPDATA%` on Windows (environment overrides still win, which keeps tests
isolated).
