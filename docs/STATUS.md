# Development status

Updated: 2026-12-22

## Active repository (Go/C)

| Area | Status |
|---|---|
| Repository split | Qt frontend + Goose backend moved to new archive repo `emilianomsilva/ugly-ducling` (fresh initial commit, docs included) |
| Go/C LVGL app | Active; builds on Linux, Windows build/packaging workflow added |
| Backend connection | In-process `backend/go/appservice` is default; Protocol v1 JSON bridge remains optional compatibility/test path |
| Shortcuts | 58 catalog shortcuts listed/recordable/clearable in Settings; conflict markers and profile/custom precedence implemented |
| Hover tooltips | Every button has hover info via accessible label or translated visible label; non-interactive tooltip overlay raised above dialogs |
| Selection | Ctrl+click toggles selection without clearing others across list, grid, tree and columns views; folders don't open on Ctrl+click |
| Theming | 12 coherent palettes (8 refined originals + One Dark, Kanagawa, GitHub Light, Gruvbox Light); per-pane and per-tab accent/tint/theme overrides persisted in layout state; target-aware color picker with spaced swatch grid and tab context menu actions |
| Icons | Cohesive 3D-style file-type icons plus 3D variants for all named icon packs and monochrome/custom tint base; color-picker palette glyph redrawn with thinner strokes |
| Naming | Product, binary, launcher, desktop entry, icons and docs use **Sucuri** only; no legacy suffixed naming remains |
| Linux install | `scripts/install.sh` installs to `~/.local/lib/sucuri`, one `~/.local/bin/sucuri` launcher, `sucuri.desktop` and icons |
| Windows portability | Backend cross-compiles for Windows; platform pty helper, Windows state dirs, Win32 drives/statfs, explorer/clipboard integration, `.exe` bridge lookup, Win32 headless tick, CMake SDL2 fallback and MSYS2 workflow added |
| Releases | `.github/workflows/release.yml` is green on Linux and Windows; publishes stable `v*` releases and a rolling `nightly` prerelease with installers/checksums and both archives; version baseline is `0.1.0` (`v0.1.0` tag) |
| Tests | Linux `ctest` 4/4 passed (`backend_protocol`, `bridge_protocol`, `backend_go_unit`, `sucuri_go`); Go vet clean; Shapeshifter regeneration check passes |
| JSON UI sync | `UI_CODEGEN=... tools/regen_ui.sh --check` passes |

## Known follow-ups

- Windows CI verifies build/smoke/packaging; interactive Windows GUI and full
  Windows feature parity need manual validation
- Windows terminal needs ConPTY (currently PTY unavailable stub)
- Windows Recycle Bin and full shell Open With integration are not yet implemented
- Windows binaries are unsigned (SmartScreen warning until code signing is added)
- Linux release artifacts target x86_64 and bundle `libSDL2`; other arches need
  additional matrix entries

## Archived legacy (`ugly-ducling`)

Qt 6 Widgets frontend + Goose backend are frozen for reference. Qt+Go is not
included as a standalone build because it depended on the Go worker in this
repository. See the archive repo's `STATUS.md` and `BUILDING.md`.
