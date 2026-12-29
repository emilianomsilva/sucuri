<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/icons/sucuri-dark-128.png">
    <img src="assets/icons/sucuri-light-128.png" alt="Sucuri" width="112">
  </picture>
</p>

<h1 align="center">Sucuri</h1>

<p align="center">
  <img src="https://img.shields.io/badge/Blood-0.0.26-b91c1c?style=flat-square" alt="Blood 0.0.26">
  <img src="https://img.shields.io/badge/GPU-wgpu--native%20Vulkan%2FD3D12-2563eb?style=flat-square" alt="wgpu-native">
  <img src="https://img.shields.io/badge/Platform-Linux%20%7C%20Windows-16a34a?style=flat-square" alt="Linux and Windows">
</p>

Sucuri is a fast, modern, multi-pane desktop file manager written in **pure Blood 0.0.26** with a GPU-accelerated native UI (`pkg/ui` + `wgpu-native`). No Go, C, Qt, Electron, or LVGL runtime is needed for the native desktop app.

The legacy Go + C/LVGL frontend (`frontend/lvgl/`) and Protocol v1 sidecars (`backend/blood/`, `backend/go/`) remain in the repository for reference and compatibility.

## Install (copy and paste)

### Linux x86_64 (bash)

Downloads the latest release, verifies `SHA256SUMS`, installs the native `sucuri` binary, all icon packs, fonts, launcher, and desktop entry under `~/.local/`:

```bash
curl -fsSL https://github.com/emilianomsilva/sucuri/releases/latest/download/install.sh | bash
```

To install a specific release tag (e.g. `v0.1.0`):

```bash
curl -fsSL https://github.com/emilianomsilva/sucuri/releases/download/v0.1.0/install.sh | SUCURI_VERSION=v0.1.0 bash
```

### Windows x86_64 (PowerShell)

Downloads `sucuri-windows-x86_64-setup.exe` and runs the per-user Inno Setup installer (`%LOCALAPPDATA%\Programs\Sucuri`):

```powershell
curl.exe -fL https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-windows-x86_64-setup.exe -o "$env:TEMP\SucuriSetup.exe"; & "$env:TEMP\SucuriSetup.exe"
```

Or via Command Prompt (`cmd.exe`):

```cmd
curl.exe -fL https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-windows-x86_64-setup.exe -o "%TEMP%\SucuriSetup.exe" && "%TEMP%\SucuriSetup.exe"
```

Silent install / uninstall notes and direct download URLs are in [`docs/RELEASES.md`](docs/RELEASES.md). Windows binaries are currently unsigned.

## Features

- **Native Pure-Blood UI** (`frontend/blood/`) rendered on GPU via `wgpu-native` with Lucide vector icons, 2× Retina HiDPI sharpness, and instant startup/shutdown.
- **Multi-pane & multi-tab browsing:** recursive vertical/horizontal splits, per-pane & per-tab theme/tint overrides, double-click empty tab strip to open a new tab, tab reordering, closed-tab reopen (`Ctrl+Shift+T`).
- **5 view modes:** List, Details (configurable & reorderable columns with lazy POSIX metadata), Grid (true centered multi-line captions + image thumbnails + `Ctrl+Wheel` zoom), Columns (Miller), and Tree.
- **Sidebar navigator:** toggle between **Places / Bookmarks / Drives** and an expandable **Tree View** navigator, with drag-and-drop onto folders, places, bookmarks, and cross-split panes.
- **14 themes & 11 icon packs:** including **Obsidian 3D** (sculpted glossy volcanic-black folders paired with vivid 3D colored extension icons), Candy 3D, Crimson 3D, Dusk 3D, Ember 3D, Forest 3D, Grape 3D, Mono, Neon 3D, Ocean 3D, and Classic.
- **Production-safe async transfers:** dedicated background OS thread (`std.tasks.PoolTasks`), 512 KiB chunked streaming copy, non-blocking folder scan, live byte progress & speed, instant mid-file Pause/Resume/Cancel, sibling `.sucuri-tmp` atomic staging, byte-length verification before rename, symlink preservation verbatim, canonical recursion guard, and full tree verification before deleting source on cross-device moves.
- **Clipboard & Undo/Redo:** `Ctrl+C`/`Ctrl+X`/`Ctrl+V` across panes, same-folder auto-duplicate (`file (1).ext`), context menu Paste / Paste into Folder, native Wayland/X11 clipboard integration (`wl-copy`/`wl-paste`/`xclip` + `WindowHost` fallback).
- **Integrated PTY Terminal:** real interactive shell (`pkg/pty`) with ANSI stripping, `Ctrl+C`, Restart, and Clear (Linux).
- **Recursive non-blocking folder sizes:** toggleable on/off in Settings across all view modes with configurable recursion depth and frame budget.
- **Rich tools & i18n:** Quick Look preview (Image, PDF, Markdown, Text, Media metadata), recursive search & Go-to-File (`Ctrl+P`), Command Palette (`Ctrl+K`), Batch Rename (`Shift+F2`), Archive create/extract, SHA-256 hash, Emoji picker, Properties/chmod/chown, custom keybinding recorder (`Default`/`Finder`/`Vim` profiles), and 842 translated keys (`en-US` / `pt-BR`).

## Build from source

### Requirements

- **Blood toolchain 0.0.26** (`~/.blood/bin/blood` on Linux, `%LOCALAPPDATA%\Programs\Blood\bin\blood.exe` on Windows)
- **Linux:** Clang 16+ (`BLOOD_CC=clang-18`), `lld`, `libxkbcommon-dev`, `libwayland-dev`, `wayland-protocols`, `libxcb1-dev`, `libxcb-xkb-dev`, `libfontconfig1-dev`, `libfreetype6-dev`, `libharfbuzz-dev`, `libvulkan-dev`
- **Windows:** LLVM/Clang (`BLOOD_CC`), Inno Setup 6 (`ISCC.exe`) for installer packaging

### Linux

```bash
cd frontend/blood
blood pkg fetch
blood check
blood test
blood build -o ../../build/sucuri
../../build/sucuri --version
```

Package tarball:

```bash
scripts/package_linux.sh dist
```

### Windows

```powershell
cd frontend\blood
blood pkg fetch
blood check
blood build -o ..\..\build\sucuri.exe
..\..\build\sucuri.exe --version
```

See [`docs/WINDOWS.md`](docs/WINDOWS.md) for Inno Setup packaging instructions.

## Architecture

- `frontend/blood/` — **primary pure-Blood 0.0.26 native UI** (`main.blood`, `views.blood`, `panels.blood`, `dialogs.blood`, `settings_view.blood`, `widgets.blood`, `state.blood`, `themes.blood`, `icons.blood`, `lucide.blood`, `fs_ops.blood`, `transfer_async.blood`, `term_pty.blood`, `extras.blood`, `migrate.blood`, `i18n.blood`)
- `frontend/lvgl/ui/assets/` — bundled filetype & 3D icon packs (including `packs/obsidian/`)
- `frontend/lvgl/ui/fonts/` — bundled `Lucide.ttf` and `DejaVuSans*.ttf`
- `assets/` — app icons (`sucuri.ico`, `sucuri-{dark,light}-*.png`, SVGs) and `emojis.json`
- `packaging/windows/sucuri.iss` — Inno Setup 6 installer script
- `scripts/` — packaging, release installer, and smoke test scripts
- `frontend/lvgl/` & `backend/` — preserved legacy Go + C/LVGL frontend and Protocol v1 sidecars

See [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md), [`docs/STATUS.md`](docs/STATUS.md), and [`docs/RELEASES.md`](docs/RELEASES.md).
