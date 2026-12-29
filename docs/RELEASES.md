# Releases and GitHub Actions

Current release baseline: **0.1.0** (tag `v0.1.0`).

## 0.1.0 highlights

- Pure **Blood 0.0.26** native GPU UI (`frontend/blood/`) with `wgpu-native` — no Go, C, LVGL, or SDL2 required at runtime.
- Multithreaded background chunked transfer worker (`std.tasks.PoolTasks`) with live progress, speed, mid-file Pause/Resume/Cancel, `.sucuri-tmp` atomic staging, and full verification.
- 14 themes, 11 icon packs (including sculpted **Obsidian 3D** folders), expandable sidebar **Tree** navigator, Grid centered multi-line captions, `Ctrl+Wheel` zoom, double-click tab creation, and interactive Linux PTY terminal.
- Full Linux x86_64 and Windows x86_64 builds, packaging, and SHA-256 checksums via GitHub Actions.

[`.github/workflows/release.yml`](../.github/workflows/release.yml) runs on:

- pushes to `main` → rolling **nightly** prerelease
- tags `v*` → stable GitHub Release
- pull requests / `workflow_dispatch` → build & test

## Install commands

### Linux x86_64 (bash)

```bash
curl -fsSL https://github.com/emilianomsilva/sucuri/releases/latest/download/install.sh | bash
```

Install a pinned tag:

```bash
curl -fsSL https://github.com/emilianomsilva/sucuri/releases/download/v0.1.0/install.sh | SUCURI_VERSION=v0.1.0 bash
```

### Windows x86_64 (PowerShell)

```powershell
curl.exe -fL https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-windows-x86_64-setup.exe -o "$env:TEMP\SucuriSetup.exe"; & "$env:TEMP\SucuriSetup.exe"
```

### Windows x86_64 (cmd.exe)

```cmd
curl.exe -fL https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-windows-x86_64-setup.exe -o "%TEMP%\SucuriSetup.exe" && "%TEMP%\SucuriSetup.exe"
```

Silent install / uninstall:

```powershell
& "$env:TEMP\SucuriSetup.exe" /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
& "$env:LOCALAPPDATA\Programs\Sucuri\unins000.exe" /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
```

## Direct download URLs

```text
https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-linux-x86_64.tar.gz
https://github.com/emilianomsilva/sucuri/releases/latest/download/install.sh
https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-windows-x86_64-setup.exe
https://github.com/emilianomsilva/sucuri/releases/latest/download/SHA256SUMS
```

Windows binaries and installer are currently unsigned (SmartScreen may warn on first run).
