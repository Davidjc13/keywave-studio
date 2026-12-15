# ==============================================================================
# KeyWave Studio — Windows 10 / 11 Installer (PowerShell)
# Installs keywave-studio.exe, creates Start Menu shortcut, and configures
# optional login autostart alongside OpenRGB SDK server.
# ==============================================================================
$ErrorActionPreference = "Stop"

$ScriptDir  = Split-Path -Parent $MyInvocation.MyCommand.Path
$RepoDir    = Split-Path -Parent $ScriptDir
$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\KeyWaveStudio"
$TargetExe  = Join-Path $InstallDir "keywave-studio.exe"

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null

$CandidateExes = @(
    (Join-Path $RepoDir "bin\keywave-studio.exe"),
    (Join-Path $RepoDir "dist\keywave-studio-windows-amd64.exe"),
    (Join-Path $RepoDir "keywave-studio.exe"),
    (Join-Path $ScriptDir "keywave-studio.exe")
)

$SourceExe = $CandidateExes | Where-Object { Test-Path $_ } | Select-Object -First 1

if (-not $SourceExe) {
    if (Get-Command go -ErrorAction SilentlyContinue) {
        Write-Host "[keywave] Building keywave-studio.exe from Go source..." -ForegroundColor Cyan
        Push-Location $RepoDir
        $env:CGO_ENABLED = "0"
        go build -trimpath -ldflags="-s -w -H=windowsgui" -o $TargetExe .\cmd\keywave-studio
        Pop-Location
    } else {
        throw "Could not find prebuilt keywave-studio.exe (or Go compiler to build it)."
    }
} else {
    Copy-Item -Force $SourceExe $TargetExe
}

Write-Host "[ok] Installed $TargetExe" -ForegroundColor Green

# Create Start Menu & Windows Startup shortcuts
$WshShell = New-Object -ComObject WScript.Shell

$StartMenuLnk = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\KeyWave Studio.lnk"
$Shortcut = $WshShell.CreateShortcut($StartMenuLnk)
$Shortcut.TargetPath = $TargetExe
$Shortcut.WorkingDirectory = $InstallDir
$Shortcut.Description = "KeyWave Studio — Universal OpenRGB & Music Spectrum Controller"
$Shortcut.Save()
Write-Host "[ok] Created Start Menu shortcut: $StartMenuLnk" -ForegroundColor Green

$StartupLnk = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Startup\KeyWave Studio Daemon.lnk"
$DaemonShortcut = $WshShell.CreateShortcut($StartupLnk)
$DaemonShortcut.TargetPath = $TargetExe
$DaemonShortcut.Arguments = "--daemon"
$DaemonShortcut.WorkingDirectory = $InstallDir
$DaemonShortcut.Description = "KeyWave Studio Background RGB & Audio Engine"
$DaemonShortcut.Save()
Write-Host "[ok] Enabled Windows Login Autostart: $StartupLnk" -ForegroundColor Green

# Launch KeyWave Studio right away
Start-Process -FilePath $TargetExe
Write-Host "`nKeyWave Studio is running! (Note: Ensure OpenRGB for Windows is installed; KeyWave auto-starts OpenRGB --server if installed in C:\Program Files\OpenRGB)." -ForegroundColor Yellow
