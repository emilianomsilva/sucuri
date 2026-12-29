# Development Status

Updated: 2026-12-29

## Primary App (`frontend/blood/` — Pure Blood 0.0.26)

| Area | Status |
|---|---|
| Native GPU UI | Pure Blood 0.0.26 + `pkg/ui` (`wgpu-native`), zero Go/C/LVGL/SDL2 runtime dependencies |
| Themes & icons | 14 built-in themes, 21 per-pane/per-tab swatches, 11 icon packs including **Obsidian 3D** glossy dark folders + 3D colored extension icons |
| Views & layout | List, Details (ordered/toggleable columns + lazy POSIX stats), Grid (centered multi-line labels + thumbnails + `Ctrl+Wheel` zoom), Columns (Miller), Tree; recursive splits; double-click empty tab bar opens new tab |
| Sidebar navigator | Toggleable **Places / Bookmarks / Drives** and expandable **Tree View** navigator (`sbtree=` persisted), drag-and-drop onto folders/places/bookmarks/panes |
| Transfers | Background OS thread (`std.tasks.PoolTasks`), 512 KiB chunked streaming copy, non-blocking tree scan, live byte progress & speed, mid-file Pause/Resume/Cancel, `.sucuri-tmp` atomic staging, byte-length & tree verification, symlink preservation, canonical self-copy guard |
| Clipboard & Undo | `Ctrl+C`/`X`/`V` across splits, same-folder auto-duplicate (`file (1).ext`), context menu Paste / Paste into Folder, Wayland/X11 + `WindowHost` clipboard sync |
| Terminal | Interactive PTY shell (`pkg/pty`) on Linux with ANSI stripping, `Ctrl+C`, Restart, Clear; graceful stub on Windows |
| Folder sizer | Non-blocking incremental recursive folder sizing across all view modes with Settings ON/OFF toggle, depth, and speed sliders |
| State persistence | Full session restore (`blood_ui.conf`, `blood_settings_extra.conf`, `blood_session_v3.txt`, `blood_bookmarks.txt`, `window.json`) |
| Localization | 842 translated keys (`en-US` / `pt-BR`) |
| Packaging & CI | GitHub Actions builds `sucuri-linux-x86_64.tar.gz` + `install.sh` and `sucuri-windows-x86_64-setup.exe` + `SHA256SUMS` for `v0.1.0` |
| Tests | 18/18 Blood tests passing (including wire-level `RouteDriver` zoom/shortcuts/copy-paste/double-click and multithreaded async transfer test) |

## Known follow-ups

- Windows interactive PTY (ConPTY) and Windows Recycle Bin integration
- Windows code signing (binaries/installer are unsigned)
- Linux `arm64` build matrix
