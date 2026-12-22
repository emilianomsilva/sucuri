# Releases and GitHub Actions

Current version baseline: **0.1.0** (stable tag `v0.1.0`).

[`.github/workflows/release.yml`](../.github/workflows/release.yml) runs on:

- pushes to `main` → builds and publishes a rolling **nightly** prerelease
- tags `v*` → builds and publishes a stable GitHub Release
- pull requests/manual dispatch → build/test only

## Jobs

- **Linux (`ubuntu-22.04`)**: installs GCC/CMake/Ninja/pkg-config/SDL2/Python,
  fetches pinned LVGL `v9.6.1`, builds Go backend + Sucuri, runs `ctest`, checks
  `./build/sucuri --version`, packages `sucuri-linux-x86_64.tar.gz`
- **Windows (`windows-latest` + MSYS2 MINGW64)**: installs MinGW GCC, CMake,
  Ninja, pkg-config, SDL2, Go, fetches the same LVGL commit, builds backend
  `.exe` files + `sucuri.exe`, runs the `--version` smoke check, packages
  `sucuri-windows-x86_64.zip` with required MinGW/SDL2 DLLs
- **Publish**: uploads both archives, `install.sh`, `install.ps1` and
  `SHA256SUMS` to GitHub Releases

## Stable download URLs

Stable release (`latest`):

```text
https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-linux-x86_64.tar.gz
https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-windows-x86_64.zip
https://github.com/emilianomsilva/sucuri/releases/latest/download/SHA256SUMS
```

Versioned release: replace `latest` with `download/vX.Y.Z`.

Rolling nightly:

```text
https://github.com/emilianomsilva/sucuri/releases/download/nightly/sucuri-linux-x86_64.tar.gz
https://github.com/emilianomsilva/sucuri/releases/download/nightly/sucuri-windows-x86_64.zip
```

## Install commands

Linux (downloads archive, verifies `SHA256SUMS`, installs launcher/icons):

```sh
curl -fsSL https://github.com/emilianomsilva/sucuri/releases/latest/download/install.sh | sh
```

Windows (PowerShell, downloads zip, verifies checksum, extracts to
`%LOCALAPPDATA%\Programs\Sucuri`, creates Start Menu shortcut):

```powershell
irm https://github.com/emilianomsilva/sucuri/releases/latest/download/install.ps1 | iex
```

Direct download with curl also works:

```sh
curl -fLO https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-linux-x86_64.tar.gz
curl.exe -fLO https://github.com/emilianomsilva/sucuri/releases/latest/download/sucuri-windows-x86_64.zip
```

Windows binaries are currently unsigned, so SmartScreen may warn on first run.
