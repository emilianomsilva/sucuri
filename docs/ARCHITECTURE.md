# Architecture

Sucuri's primary application is a **pure Blood 0.0.26 native GPU desktop app** under `frontend/blood/`, powered by Blood's `pkg/ui` (`wgpu-native` Vulkan/Direct3D 12), `pkg/image`, and `pkg/pty`.

```text
frontend/blood/
  main.blood            # Runner loop, keyboard shortcuts, RouteDriver dispatch, transfer coordinator
  views.blood           # App bar, ribbon, sidebar (Places | Tree), tab strip, 5 file views, splits
  panels.blood          # Preview panel, Search, Go-to-File Finder, Transfers queue, PTY Terminal
  dialogs.blood         # Context menus, Pane appearance picker, Command Palette, Properties, Modals
  settings_view.blood   # 6-page Settings modal (Appearance, Layout, Files, Performance, Shortcuts, About)
  widgets.blood         # Reusable chrome widgets, auto-appearing scrollbar (`scroll_with_bar`), toasts
  state.blood           # AppState, TabState, PaneState, SplitNode, Msg enum
  themes.blood          # 14 palettes + 21 accent swatches + tint blending
  icons.blood           # PNG atlas loader for 11 icon packs (incl. Obsidian 3D) + image thumbnails
  lucide.blood          # Vector Lucide icon font glyph map & font resolver
  fs_ops.blood          # Filesystem ops, trash, safe copy/move guards, OS clipboard, terminal launcher
  transfer_async.blood  # Background OS thread worker (std.tasks.PoolTasks), 512 KiB chunked streaming
  term_pty.blood        # Interactive PTY shell wrapper + ANSI escape stripper (Linux)
  extras.blood          # Drives, detailed POSIX stats, open-with apps, settings persistence, column order
  migrate.blood         # Config/session/bookmark persistence & Go-config import helpers
  i18n.blood            # 842 translated UI strings (en-US / pt-BR)
```

## Concurrency & Production Safety

- **Transfers (`transfer_async.blood`):** runs on a dedicated OS thread via `std.tasks.PoolTasks` + `scope`/`fork`. Communicates with the UI thread strictly via lock-free `Channel`/`Sink` and `Atomic` flags (`paused`, `cancel_all`, `cancel_job`). Copies in 512 KiB chunks into `.name.sucuri-tmp`, verifies exact byte length after close, then atomically renames into place. Cancelling or exiting cleans up `.sucuri-tmp` immediately. Cross-device moves run `verify_tree_match` before removing the source. Same-filesystem moves use atomic `rename`.
- **Folder sizer:** incremental stack-based walker inside `.Draw` with configurable recursion depth and per-frame budget (< 2 ms/frame).
- **PTY terminal:** non-blocking `read_within` polling inside `.Draw` on Linux; gracefully disabled stub on Windows.

## State Persistence

Configuration and session state live under `$XDG_CONFIG_HOME/sucuri` (Linux) or `%APPDATA%/sucuri` (Windows):
- `blood_ui.conf` — theme, view mode, sort, sidebar/preview widths, toolbar mode, icon pack
- `blood_settings_extra.conf` — all extended settings (including `sbtree=`, `fsz=`, `ctrlw=`, `corder=`, fonts, opacity, conflict policy)
- `blood_session_v3.txt` — recursive split tree, panes, tabs, history/forward stacks, selection
- `blood_bookmarks.txt` — bookmarks with independent custom labels
- `window.json` — window size

## Preserved Legacy Components

`frontend/lvgl/` (Go + C/LVGL 9.6.1) and `backend/` (Protocol v1 sidecars) are kept in the tree for historical reference and compatibility.
