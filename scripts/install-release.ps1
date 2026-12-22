# Install a Sucuri GitHub release for the current Windows user.
# Usage:
#   irm https://github.com/emilianomsilva/sucuri/releases/latest/download/install.ps1 | iex
param(
    [string]$Version = "latest"
)

$ErrorActionPreference = "Stop"

if ($Version -eq "latest") {
    $base = "https://github.com/emilianomsilva/sucuri/releases/latest/download"
} else {
    $base = "https://github.com/emilianomsilva/sucuri/releases/download/$Version"
}

$tmp = Join-Path $env:TEMP ("sucuri-install-" + [guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $tmp -Force | Out-Null
try {
    $zip = Join-Path $tmp "sucuri-windows-x86_64.zip"
    Invoke-WebRequest -UseBasicParsing -Uri "$base/sucuri-windows-x86_64.zip" -OutFile $zip

    try {
        $sums = Join-Path $tmp "SHA256SUMS"
        Invoke-WebRequest -UseBasicParsing -Uri "$base/SHA256SUMS" -OutFile $sums
        $line = Get-Content $sums | Where-Object { $_ -match ' sucuri-windows-x86_64\.zip$' } | Select-Object -First 1
        if ($line) {
            $expected = ($line -split '\s+')[0].ToLowerInvariant()
            $actual = (Get-FileHash -Algorithm SHA256 -Path $zip).Hash.ToLowerInvariant()
            if ($actual -ne $expected) {
                throw "SHA256 mismatch for sucuri-windows-x86_64.zip"
            }
        }
    } catch {
        if ($_.Exception.Message -like "SHA256 mismatch*") { throw }
        Write-Warning "Checksum file unavailable; continuing without verification"
    }

    $unpack = Join-Path $tmp "unpack"
    Expand-Archive -Path $zip -DestinationPath $unpack -Force
    $src = Join-Path $unpack "sucuri-windows-x86_64"
    if (-not (Test-Path (Join-Path $src "sucuri.exe"))) {
        throw "Archive does not contain sucuri.exe"
    }

    $installDir = Join-Path $env:LOCALAPPDATA "Programs\Sucuri"
    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    Copy-Item -Path (Join-Path $src "*") -Destination $installDir -Recurse -Force

    $startMenu = [Environment]::GetFolderPath("Programs")
    $shell = New-Object -ComObject WScript.Shell
    $shortcut = $shell.CreateShortcut((Join-Path $startMenu "Sucuri.lnk"))
    $shortcut.TargetPath = Join-Path $installDir "sucuri.exe"
    $shortcut.WorkingDirectory = $installDir
    $shortcut.IconLocation = (Join-Path $installDir "sucuri.exe") + ",0"
    $shortcut.Save()

    Write-Host "Installed Sucuri to $installDir"
    Write-Host "Launch it from the Start Menu or run: $installDir\sucuri.exe"
} finally {
    Remove-Item -Path $tmp -Recurse -Force -ErrorAction SilentlyContinue
}
