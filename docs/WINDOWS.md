# Building on Windows

Sucuri's native pure-Blood UI builds natively on Windows x86_64 using the **Blood 0.0.26** toolchain and LLVM/Clang, and is packaged as a per-user Inno Setup 6 installer (`sucuri-windows-x86_64-setup.exe`).

## Requirements

- Blood toolchain **0.0.26** (`%LOCALAPPDATA%\Programs\Blood\bin\blood.exe`)
- LLVM / Clang (`choco install llvm -y`, with `BLOOD_CC` pointing to `clang.exe`)
- Inno Setup 6 (`choco install innosetup -y`) for installer packaging

## Build

```powershell
cd frontend\blood
blood pkg fetch
blood check
blood build -o ..\..\build\sucuri.exe
..\..\build\sucuri.exe --version
```

Package installer (from Git Bash / MSYS2):

```bash
SUCURI_APP_VERSION=0.1.0 SUCURI_BUILD_DATE="$(date -u +%Y-%m-%d)" scripts/package_windows.sh dist
```

The installer bundles `sucuri.exe`, any runtime `.dll` files emitted alongside it, all icon packs under `assets/`, fonts (`Lucide.ttf`, `DejaVuSans*.ttf`), and `sucuri.ico`.

## Windows support status

- Native GPU rendering via `wgpu-native` (Direct3D 12 / Vulkan)
- `USERPROFILE`, `APPDATA`, and `LOCALAPPDATA` paths for home, settings, and trash
- Backslash and forward-slash path parsing in `base_name` / `parent_dir`
- Opens files with `explorer.exe`
- Embedded PTY terminal is gracefully disabled on Windows (pending ConPTY backend)
- Installer is currently unsigned
