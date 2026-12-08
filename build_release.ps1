$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $Root

Write-Host "==> 1. Preparing bundled binaries (ffmpeg.exe + standalone yt-dlp.exe)..." -ForegroundColor Cyan
New-Item -ItemType Directory -Force -Path "$Root\release_bin" | Out-Null
New-Item -ItemType Directory -Force -Path "$Root\dist" | Out-Null

$ytdlpTarget = "$Root\release_bin\yt-dlp.exe"
if (-not (Test-Path $ytdlpTarget)) {
    Write-Host "    Downloading latest standalone yt-dlp.exe from GitHub..."
    Invoke-WebRequest -Uri "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp.exe" -OutFile $ytdlpTarget
}

$ffmpegTarget = "$Root\release_bin\ffmpeg.exe"
if (-not (Test-Path $ffmpegTarget)) {
    $ffCmd = Get-Command ffmpeg.exe -ErrorAction SilentlyContinue
    if ($ffCmd) {
        Copy-Item $ffCmd.Source $ffmpegTarget
    } elseif (Test-Path "C:\ffmpeg-8.1.2-essentials_build\ffmpeg-8.1.2-essentials_build\bin\ffmpeg.exe") {
        Copy-Item "C:\ffmpeg-8.1.2-essentials_build\ffmpeg-8.1.2-essentials_build\bin\ffmpeg.exe" $ffmpegTarget
    } else {
        throw "ffmpeg.exe not found! Place ffmpeg.exe into $Root\release_bin\ and re-run."
    }
}

Write-Host "==> 2. Building standalone Velt.exe with Wails..." -ForegroundColor Cyan
wails build -clean

Write-Host "==> 3. Packaging Firefox extension ZIP (forward-slash AMO compliant)..." -ForegroundColor Cyan
$extZip = "$Root\dist\velt-companion-2.1.1.zip"
if (Test-Path $extZip) { Remove-Item $extZip -Force }
Push-Location "$Root\extension"
tar.exe -a -c -f $extZip *
Pop-Location
Write-Host "    Created: $extZip" -ForegroundColor Green

Write-Host "==> 4. Building Windows Installer (Velt-Setup.exe)..." -ForegroundColor Cyan
$isccCandidates = @(
    "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
    "$env:ProgramFiles\Inno Setup 6\ISCC.exe",
    "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe"
)
$iscc = $isccCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1

if ($iscc) {
    & $iscc "$Root\installer\Velt_Setup.iss"
    Write-Host "`nDONE! Release files in $Root\dist:" -ForegroundColor Green
    Get-ChildItem "$Root\dist" | Format-Table Name, Length -AutoSize
} else {
    Write-Host "    Inno Setup 6 not found. Install it with: winget install -e --id JRSoftware.InnoSetup" -ForegroundColor Yellow
}
