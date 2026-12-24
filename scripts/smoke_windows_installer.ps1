param(
    [string]$Setup = "dist\sucuri-windows-x86_64-setup.exe"
)

$ErrorActionPreference = "Stop"

Add-Type -TypeDefinition @"
using System;
using System.Text;
using System.Runtime.InteropServices;
public static class SucuriWinText {
    public delegate bool EnumProc(IntPtr hWnd, IntPtr lParam);
    [DllImport("user32.dll")]
    public static extern bool EnumChildWindows(IntPtr hWnd, EnumProc lpEnumFunc, IntPtr lParam);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)]
    public static extern int GetWindowText(IntPtr hWnd, StringBuilder lpString, int nMaxCount);
    public static string Dump(IntPtr hwnd) {
        var sb = new StringBuilder();
        EnumChildWindows(hwnd, delegate(IntPtr h, IntPtr l) {
            var t = new StringBuilder(4096);
            GetWindowText(h, t, t.Capacity);
            if (t.Length > 0) sb.AppendLine(t.ToString());
            return true;
        }, IntPtr.Zero);
        return sb.ToString();
    }
}
"@

function Wait-WithTimeout {
    param(
        [System.Diagnostics.Process]$Process,
        [int]$Seconds,
        [string]$What,
        [string]$LogPath
    )
    Write-Host "Waiting for $What (pid $($Process.Id))..."
    for ($i = 0; $i -lt $Seconds; $i++) {
        $Process.Refresh()
        if ($Process.HasExited) {
            try { $Process.WaitForExit() } catch { }
            return
        }
        Start-Sleep -Seconds 1
    }
    Write-Host "$What timed out after $Seconds s; process tree:"
    Get-CimInstance Win32_Process | Where-Object {
        $_.ProcessId -eq $Process.Id -or $_.ParentProcessId -eq $Process.Id
    } | Select-Object ProcessId, ParentProcessId, Name, CommandLine | Format-Table -AutoSize | Out-String | Write-Host
    try {
        $Process.Refresh()
        Write-Host "Process state: HasExited=$($Process.HasExited) MainWindowTitle='$($Process.MainWindowTitle)' Handle=$($Process.MainWindowHandle) Threads=$($Process.Threads.Count) CPU=$($Process.CPU)"
        if ($Process.MainWindowHandle -ne 0) {
            Write-Host "Dialog text:"
            Write-Host ([SucuriWinText]::Dump($Process.MainWindowHandle))
        }
    } catch { }
    try {
        Get-ChildItem -Path (Split-Path $Process.MainModule.FileName) -ErrorAction SilentlyContinue |
            Select-Object Name, Length | Format-Table -AutoSize | Out-String | Write-Host
    } catch { }
    try { $Process.Kill() } catch { }
    if ($LogPath -and (Test-Path $LogPath)) {
        Write-Host "----- $LogPath -----"
        Get-Content -Path $LogPath -Tail 120 | Write-Host
    }
    throw "$What timed out after $Seconds s"
}

if (!(Test-Path $Setup)) {
    throw "setup exe missing: $Setup"
}
$setupPath = (Resolve-Path $Setup).Path
$dir = Join-Path $env:RUNNER_TEMP "SucuriInstall"
if (Test-Path $dir) {
    Remove-Item -Recurse -Force $dir
}
$log = Join-Path $env:RUNNER_TEMP "sucuri-install.log"
if (Test-Path $log) {
    Remove-Item -Force $log
}

Write-Host "Installing $setupPath to $dir..."
$p = Start-Process -FilePath $setupPath `
    -ArgumentList "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/DIR=$dir", "/LOG=$log" `
    -PassThru
Wait-WithTimeout -Process $p -Seconds 150 -What "installer" -LogPath $log
$installExit = $p.ExitCode
if ($null -eq $installExit) { $installExit = 0 }
if ($installExit -ne 0) {
    if (Test-Path $log) { Get-Content $log -Tail 120 | Write-Host }
    throw "installer exited with $installExit"
}
if (!(Test-Path (Join-Path $dir "sucuri.exe"))) {
    throw "sucuri.exe missing after install"
}
if (!(Test-Path (Join-Path $dir "sucuri-bridge.exe"))) {
    throw "sucuri-bridge.exe missing after install"
}

$startMenu = [Environment]::GetFolderPath("Programs")
$shortcut = Get-ChildItem -Path $startMenu -Filter "Sucuri.lnk" -Recurse -ErrorAction SilentlyContinue | Select-Object -First 1
if (!$shortcut) {
    throw "Start Menu shortcut missing after install"
}
Write-Host "Start Menu shortcut: $($shortcut.FullName)"

Write-Host "Installed binaries and DLLs:"
Get-ChildItem -Path $dir -Include "*.exe","*.dll" -File -Recurse |
    Select-Object Name, Length | Format-Table -AutoSize | Out-String | Write-Host

if (!(Test-Path (Join-Path $dir "SDL2.dll"))) {
    throw "SDL2.dll missing after install"
}

$versionOut = Join-Path $env:RUNNER_TEMP "sucuri-version.txt"
$versionErr = Join-Path $env:RUNNER_TEMP "sucuri-version.err"
Remove-Item -Force $versionOut, $versionErr -ErrorAction SilentlyContinue
$vp = Start-Process -FilePath (Join-Path $dir "sucuri.exe") -ArgumentList "--version" -WorkingDirectory $dir `
    -RedirectStandardOutput $versionOut -RedirectStandardError $versionErr -PassThru
Wait-WithTimeout -Process $vp -Seconds 30 -What "installed sucuri --version" -LogPath $log
Get-Content $versionOut -ErrorAction SilentlyContinue | Out-Host
$versionExit = $vp.ExitCode
if ($null -eq $versionExit) { $versionExit = 0 }
if ($versionExit -ne 0) {
    Get-Content $versionErr -ErrorAction SilentlyContinue | Out-Host
    throw "installed sucuri --version failed: $versionExit"
}

# Verify SDL2 (+ sdl2-compat -> SDL3.dll and all transitive DLLs) loads
# without MSYS2/MinGW directories on PATH, matching a clean end-user Windows PC.
$origPath = $env:PATH
$origVideo = $env:SDL_VIDEODRIVER
$sdlOut = Join-Path $env:RUNNER_TEMP "sucuri-sdl.txt"
$sdlErr = Join-Path $env:RUNNER_TEMP "sucuri-sdl.err"
Remove-Item -Force $sdlOut, $sdlErr -ErrorAction SilentlyContinue
try {
    $env:PATH = (($origPath -split ';') | Where-Object { $_ -and $_ -notmatch '(?i)(msys|mingw)' }) -join ';'
    $env:SDL_VIDEODRIVER = "dummy"
    $sp = Start-Process -FilePath (Join-Path $dir "sucuri.exe") -ArgumentList "--check-sdl" -WorkingDirectory $dir `
        -RedirectStandardOutput $sdlOut -RedirectStandardError $sdlErr -PassThru
    Wait-WithTimeout -Process $sp -Seconds 30 -What "installed sucuri --check-sdl" -LogPath $log
    Get-Content $sdlOut -ErrorAction SilentlyContinue | Out-Host
    $sdlExit = $sp.ExitCode
    if ($null -eq $sdlExit) { $sdlExit = 0 }
    if ($sdlExit -ne 0) {
        Get-Content $sdlErr -ErrorAction SilentlyContinue | Out-Host
        throw "installed sucuri --check-sdl failed: $sdlExit"
    }
} finally {
    $env:PATH = $origPath
    $env:SDL_VIDEODRIVER = $origVideo
}

$unins = Join-Path $dir "unins000.exe"
if (!(Test-Path $unins)) {
    throw "uninstaller missing"
}
$uninsLog = Join-Path $env:RUNNER_TEMP "sucuri-uninstall.log"
if (Test-Path $uninsLog) {
    Remove-Item -Force $uninsLog
}
Write-Host "Uninstalling..."
$u = Start-Process -FilePath $unins `
    -ArgumentList "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/LOG=$uninsLog" `
    -PassThru
Wait-WithTimeout -Process $u -Seconds 150 -What "uninstaller" -LogPath $uninsLog
$uninstallExit = $u.ExitCode
if ($null -eq $uninstallExit) { $uninstallExit = 0 }
if ($uninstallExit -ne 0) {
    if (Test-Path $uninsLog) { Get-Content $uninsLog -Tail 120 | Write-Host }
    throw "uninstaller exited with $uninstallExit"
}
if (Test-Path (Join-Path $dir "sucuri.exe")) {
    throw "sucuri.exe remained after uninstall"
}
if (Get-ChildItem -Path $startMenu -Filter "Sucuri.lnk" -Recurse -ErrorAction SilentlyContinue | Select-Object -First 1) {
    throw "Start Menu shortcut remained after uninstall"
}
Write-Host "Windows installer smoke test passed."
