# Building on Windows

Official CI uses the MSYS2 **MINGW64** environment (cgo requires GCC/MinGW; the
Windows release is built on every push/tag by GitHub Actions) and packages a
per-user Inno Setup installer.

## Requirements

Install MSYS2 and from an MINGW64 shell:

```sh
pacman -S --needed \
  mingw-w64-x86_64-gcc \
  mingw-w64-x86_64-cmake \
  mingw-w64-x86_64-ninja \
  mingw-w64-x86_64-pkgconf \
  mingw-w64-x86_64-SDL2 \
  git
```

Also install [Inno Setup 6](https://jrsoftware.org/isinfo.php) (CI uses
`choco install innosetup -y`; `ISCC.exe` is auto-detected or can be passed via
`ISCC`). Install Go ≥ 1.22 for Windows and make sure `go` is on `PATH` inside
MSYS2 (`actions/setup-go` with `path-type: inherit` does this in CI).

## Build

```sh
git clone --depth 1 --branch v9.6.1 https://github.com/lvgl/lvgl.git third_party/lvgl
scripts/build_go_backend.sh
WIN_PWD="$(cygpath -m "$PWD")"
cmake -S . -B build -G Ninja -DCMAKE_BUILD_TYPE=Release \
  -DLVGL_SOURCE_DIR="$WIN_PWD/third_party/lvgl" -DCMAKE_C_COMPILER=gcc \
  -DSUCURI_APP_VERSION=0.1.2 -DSUCURI_BUILD_DATE="$(date -u +%Y-%m-%d)"
cmake --build build --target sucuri_app -j"$(nproc)"
./build/sucuri.exe --version
SUCURI_APP_VERSION=0.1.2 SUCURI_BUILD_DATE="$(date -u +%Y-%m-%d)" \
  scripts/package_windows.sh dist
```

The output is `dist/sucuri-windows-x86_64-setup.exe` (Inno Setup script in
`packaging/windows/sucuri.iss`), bundling `sucuri.exe`, `sucuri-bridge.exe`,
`sucuri-worker.exe`, `assets/emojis.json` and required MinGW/SDL2 DLLs. The
installer is per-user (`%LOCALAPPDATA%\Programs\Sucuri`), creates Start Menu
shortcut and uninstall entry, and supports `/VERYSILENT /SUPPRESSMSGBOXES
/NORESTART`.

## Windows support status

- Builds, packages and smoke-tests (install/version/uninstall) through the
  GitHub Actions Windows runner
- Default app runs the Go backend in-process (no bridge IPC/framing)
- Win32 logical drive enumeration and disk-space totals
- `explorer.exe` open; text clipboard through SDL with backend fallback; file
  copy/cut/paste interop with Explorer through native `CF_HDROP` and
  `Preferred DropEffect` (copy/move intent)
- Set `SUCURI_DEBUG_DISPLAY=1` to log display DPI, window/pixel size, renderer
  output and LVGL resolution diagnostics
- DPI-aware per-monitor Windows rendering (`permonitorv2`, 1:1 pixels) to
  avoid compositor bitmap scaling blur
- XDG-style app-local trash folder remains app-local (not Windows Recycle Bin)
- PTY terminal uses the non-Linux stub and reports unavailable until a ConPTY
  backend is added
- Linux desktop `open with` desktop-file discovery is not ported; opens files
  with the system default association
- Path/root/breadcrumb handling is filesystem-aware for `C:\` and UNC paths
- Binaries and setup installer are unsigned; Authenticode signing is a
  follow-up once a certificate is available
