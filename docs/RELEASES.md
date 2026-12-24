# Releases and GitHub Actions

Current version baseline: **0.1.2** (target tag `v0.1.2`).

[`.github/workflows/release.yml`](../.github/workflows/release.yml) runs on:

- pushes to `main` → builds and publishes a rolling **nightly** prerelease
- tags `v*` → builds and publishes a stable GitHub Release
- pull requests/manual dispatch → build/test only

## Version and build metadata

A `metadata` job computes the version and UTC build date once per workflow run
so Linux and Windows binaries match:

- tag `vX.Y.Z` → product version `X.Y.Z` (for example `v0.1.2` → `0.1.2`)
- `main`/nightly or pull requests → `0.1.2-dev+<short-sha>`
- build date is UTC `YYYY-MM-DD`; set `SOURCE_DATE_EPOCH` for reproducible dates

The values are injected into `--version` and Settings → About by the Go linker
via `frontend/lvgl/go_build.cmake` (`main.appVersion`, `main.buildDate`).

## Jobs

- **Linux (`ubuntu-22.04`)**: installs GCC/CMake/Ninja/pkg-config/SDL2/Python,
  fetches pinned LVGL `v9.6.1`, builds Go backend + Sucuri, runs `ctest`,
  checks `./build/sucuri --version`, packages `sucuri-linux-x86_64.tar.gz`
- **Windows (`windows-latest` + MSYS2 MINGW64)**: installs Inno Setup 6,
  MinGW GCC, CMake, Ninja, pkg-config, SDL2 and Go; fetches the same LVGL
  commit; builds backend `.exe` files + `sucuri.exe`; runs the `--version`
  smoke check; packages `sucuri-windows-x86_64-setup.exe` with required
  MinGW/SDL2 DLLs; silent-installs, checks the Start Menu shortcut and
  `--version`, then silent-uninstalls
- **Publish**: uploads `sucuri-linux-x86_64.tar.gz`, `install.sh`,
  `sucuri-windows-x86_64-setup.exe` and `SHA256SUMS` to GitHub Releases.
  Obsolete `install.ps1`/portable zip assets are removed from rolling releases.

## Stable download URLs

Stable release (`latest`):

```text
https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-linux-x86_64.tar.gz
https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-windows-x86_64-setup.exe
https://github.com/emilianomsilva/sucuri/releases/latest/download/SHA256SUMS
```

Versioned release: replace `latest` with `download/vX.Y.Z`.

Rolling nightly:

```text
https://github.com/emilianomsilva/sucuri/releases/download/nightly/sucuri-linux-x86_64.tar.gz
https://github.com/emilianomsilva/sucuri/releases/download/nightly/sucuri-windows-x86_64-setup.exe
```

## Install commands

Linux (downloads archive, verifies `SHA256SUMS`, installs launcher/icons):

```sh
curl -fsSL https://github.com/emilianomsilva/sucuri/releases/latest/download/install.sh | sh
```

Windows (PowerShell; downloads the unsigned per-user Inno Setup installer and
runs it):

```powershell
curl.exe -fL https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-windows-x86_64-setup.exe -o "$env:TEMP\SucuriSetup.exe"; & "$env:TEMP\SucuriSetup.exe"
```

The installer installs to `%LOCALAPPDATA%\Programs\Sucuri`, creates a Start
Menu shortcut and an uninstall entry, and supports silent install/removal:

```powershell
& "$env:TEMP\SucuriSetup.exe" /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
& "$env:LOCALAPPDATA\Programs\Sucuri\unins000.exe" /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
```

Direct download with curl also works:

```sh
curl -fLO https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-linux-x86_64.tar.gz
curl.exe -fLO https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-windows-x86_64-setup.exe
```

Windows binaries and the installer are currently unsigned, so SmartScreen may
warn on first run.
