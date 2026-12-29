param(
    [string]$Setup = "dist\sucuri-windows-x86_64-setup.exe"
)

$ErrorActionPreference = "Stop"

if (!(Test-Path $Setup)) {
    throw "setup exe missing: $Setup"
}
$setupPath = (Resolve-Path $Setup).Path
$dir = Join-Path $env:RUNNER_TEMP "SucuriInstall"
if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }
$log = Join-Path $env:RUNNER_TEMP "sucuri-install.log"
if (Test-Path $log) { Remove-Item -Force $log }

Write-Host "Installing $setupPath to $dir..."
$p = Start-Process -FilePath $setupPath `
    -ArgumentList "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/DIR=$dir", "/LOG=$log" `
    -Wait -PassThru
if ($p.ExitCode -ne 0) {
    if (Test-Path $log) { Get-Content $log -Tail 120 | Write-Host }
    throw "installer exited with $($p.ExitCode)"
}

foreach ($rel in @("sucuri.exe", "assets\filetypes\folder_64.png", "assets\filetypes\packs\obsidian\folder_64.png", "fonts\Lucide.ttf")) {
    if (!(Test-Path (Join-Path $dir $rel))) {
        throw "$rel missing after install"
    }
}

$startMenu = [Environment]::GetFolderPath("Programs")
$shortcut = Get-ChildItem -Path $startMenu -Filter "Sucuri.lnk" -Recurse -ErrorAction SilentlyContinue | Select-Object -First 1
if (!$shortcut) { throw "Start Menu shortcut missing after install" }
Write-Host "Start Menu shortcut: $($shortcut.FullName)"

$versionOut = Join-Path $env:RUNNER_TEMP "sucuri-version.txt"
$versionErr = Join-Path $env:RUNNER_TEMP "sucuri-version.err"
Remove-Item -Force $versionOut, $versionErr -ErrorAction SilentlyContinue
$vp = Start-Process -FilePath (Join-Path $dir "sucuri.exe") -ArgumentList "--version" -WorkingDirectory $dir `
    -RedirectStandardOutput $versionOut -RedirectStandardError $versionErr -Wait -PassThru
Get-Content $versionOut -ErrorAction SilentlyContinue | Out-Host
if ($vp.ExitCode -ne 0) {
    Get-Content $versionErr -ErrorAction SilentlyContinue | Out-Host
    throw "installed sucuri --version failed: $($vp.ExitCode)"
}

$unins = Join-Path $dir "unins000.exe"
if (!(Test-Path $unins)) { throw "uninstaller missing" }
$uninsLog = Join-Path $env:RUNNER_TEMP "sucuri-uninstall.log"
Remove-Item -Force $uninsLog -ErrorAction SilentlyContinue
Write-Host "Uninstalling..."
$u = Start-Process -FilePath $unins `
    -ArgumentList "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/LOG=$uninsLog" `
    -Wait -PassThru
if ($u.ExitCode -ne 0) {
    if (Test-Path $uninsLog) { Get-Content $uninsLog -Tail 120 | Write-Host }
    throw "uninstaller exited with $($u.ExitCode)"
}
if (Test-Path (Join-Path $dir "sucuri.exe")) {
    throw "sucuri.exe remained after uninstall"
}
Write-Host "Windows installer smoke test passed."
