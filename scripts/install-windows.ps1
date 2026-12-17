# ==============================================================================
# KeyWave Studio — Windows 10 / 11 All-in-One Installer (PowerShell)
# Installs KeyWave Studio, installs OpenRGB SDK Server if missing (via winget
# or official OpenRGB Windows 64-bit ZIP), creates Start Menu & Login Autostart
# shortcuts, and launches both services.
# ==============================================================================
param(
    [switch]$SkipOpenRGB,
    [switch]$NoAutostart
)

$ErrorActionPreference = "Stop"

$ScriptDir   = Split-Path -Parent $MyInvocation.MyCommand.Path
$RepoDir     = Split-Path -Parent $ScriptDir
$InstallDir  = Join-Path $env:LOCALAPPDATA "Programs\KeyWaveStudio"
$OpenRGBDir  = Join-Path $env:LOCALAPPDATA "Programs\OpenRGB"
$TargetExe   = Join-Path $InstallDir "keywave-studio.exe"

function Find-OpenRGB {
    $cmd = Get-Command "OpenRGB.exe" -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $candidates = @(
        (Join-Path $OpenRGBDir "OpenRGB.exe"),
        (Join-Path $OpenRGBDir "OpenRGB Windows 64-bit\OpenRGB.exe"),
        (Join-Path $InstallDir "OpenRGB\OpenRGB.exe"),
        (Join-Path $env:ProgramFiles "OpenRGB\OpenRGB.exe"),
        (Join-Path ${env:ProgramFiles(x86)} "OpenRGB\OpenRGB.exe"),
        "C:\OpenRGB\OpenRGB.exe"
    )
    foreach ($c in $candidates) {
        if ($c -and (Test-Path $c)) { return $c }
    }
    return $null
}

function Install-OpenRGB {
    Write-Host "[keywave] OpenRGB not found — installing OpenRGB SDK Server..." -ForegroundColor Cyan

    # 1. Try winget first (built into Windows 10/11)
    if (Get-Command winget -ErrorAction SilentlyContinue) {
        Write-Host "[keywave] Installing OpenRGB via winget..." -ForegroundColor Cyan
        try {
            & winget install --id CalcProgrammer1.OpenRGB --exact --silent --accept-package-agreements --accept-source-agreements
            $found = Find-OpenRGB
            if ($found) { return $found }
        } catch {
            Write-Host "[warn] winget install did not complete; falling back to official OpenRGB ZIP..." -ForegroundColor Yellow
        }
    }

    # 2. Fallback: download official OpenRGB Windows 64-bit portable ZIP
    $zipUrl = "https://openrgb.org/releases/release_0.9/OpenRGB_0.9_Windows_64_b5f46e3.zip"
    try {
        $html = (Invoke-WebRequest -Uri "https://openrgb.org/releases.html" -UseBasicParsing -TimeoutSec 15).Content
        if ($html -match '(https?://[^\s"''<>]+OpenRGB[^\s"''<>]*Windows_64[^\s"''<>]*\.zip|releases/[^\s"''<>]+OpenRGB[^\s"''<>]*Windows_64[^\s"''<>]*\.zip)') {
            $m = $Matches[1]
            if ($m -notmatch '^https?://') { $m = "https://openrgb.org/" + $m.TrimStart('/') }
            $zipUrl = $m
        }
    } catch {
        # Keep default official 0.9 URL
    }

    $tmpZip = Join-Path $env:TEMP "OpenRGB_Windows_64.zip"
    $tmpDir = Join-Path $env:TEMP "OpenRGB_Extract"
    if (Test-Path $tmpDir) { Remove-Item -Recurse -Force $tmpDir }

    Write-Host "[keywave] Downloading $zipUrl ..." -ForegroundColor Cyan
    Invoke-WebRequest -Uri $zipUrl -OutFile $tmpZip -UseBasicParsing
    Expand-Archive -Path $tmpZip -DestinationPath $tmpDir -Force
    Remove-Item -Force $tmpZip -ErrorAction SilentlyContinue

    $exeItem = Get-ChildItem -Path $tmpDir -Filter "OpenRGB.exe" -Recurse | Select-Object -First 1
    if (-not $exeItem) {
        throw "Downloaded OpenRGB archive did not contain OpenRGB.exe."
    }

    New-Item -ItemType Directory -Force -Path $OpenRGBDir | Out-Null
    Copy-Item -Path (Join-Path $exeItem.DirectoryName "*") -Destination $OpenRGBDir -Recurse -Force
    Remove-Item -Recurse -Force $tmpDir -ErrorAction SilentlyContinue

    $installed = Join-Path $OpenRGBDir "OpenRGB.exe"
    Write-Host "[ok] Installed OpenRGB SDK Server to $installed" -ForegroundColor Green
    return $installed
}

# 1. Install KeyWave Studio binary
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

# 2. Ensure OpenRGB SDK Server is installed
$OpenRGBExe = Find-OpenRGB
if (-not $OpenRGBExe -and -not $SkipOpenRGB) {
    $OpenRGBExe = Install-OpenRGB
} elseif ($OpenRGBExe) {
    Write-Host "[ok] Found existing OpenRGB at $OpenRGBExe" -ForegroundColor Green
}

# 3. Create Start Menu & Windows Login Autostart shortcuts
$WshShell = New-Object -ComObject WScript.Shell

$StartMenuLnk = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\KeyWave Studio.lnk"
$Shortcut = $WshShell.CreateShortcut($StartMenuLnk)
$Shortcut.TargetPath = $TargetExe
$Shortcut.WorkingDirectory = $InstallDir
$Shortcut.Description = "KeyWave Studio — Universal OpenRGB & Music Spectrum Controller"
$Shortcut.Save()
Write-Host "[ok] Created Start Menu shortcut: $StartMenuLnk" -ForegroundColor Green

if (-not $NoAutostart) {
    $StartupDir = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Startup"
    if ($OpenRGBExe) {
        $OrgbLnk = Join-Path $StartupDir "OpenRGB SDK Server.lnk"
        $OrgbSc = $WshShell.CreateShortcut($OrgbLnk)
        $OrgbSc.TargetPath = $OpenRGBExe
        $OrgbSc.Arguments = "--server --startminimized"
        $OrgbSc.WorkingDirectory = (Split-Path -Parent $OpenRGBExe)
        $OrgbSc.Description = "OpenRGB Background SDK Server for KeyWave Studio"
        $OrgbSc.Save()
        Write-Host "[ok] Enabled OpenRGB Server login autostart: $OrgbLnk" -ForegroundColor Green
    }

    $StartupLnk = Join-Path $StartupDir "KeyWave Studio Daemon.lnk"
    $DaemonShortcut = $WshShell.CreateShortcut($StartupLnk)
    $DaemonShortcut.TargetPath = $TargetExe
    $DaemonShortcut.Arguments = "--daemon"
    $DaemonShortcut.WorkingDirectory = $InstallDir
    $DaemonShortcut.Description = "KeyWave Studio Background RGB & Audio Engine"
    $DaemonShortcut.Save()
    Write-Host "[ok] Enabled KeyWave Daemon login autostart: $StartupLnk" -ForegroundColor Green
}

# 4. Launch OpenRGB Server & KeyWave Studio
if ($OpenRGBExe) {
    Start-Process -FilePath $OpenRGBExe -ArgumentList "--server --startminimized" -WindowStyle Hidden
    Start-Sleep -Milliseconds 700
}
Start-Process -FilePath $TargetExe
Write-Host "`nKeyWave Studio & OpenRGB Server are installed and running!" -ForegroundColor Green
