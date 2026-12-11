param(
    [string]$Version = "",
    [string]$Repo = "carlosegomesdev/godesk"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if (-not $Version) {
    $Version = (Get-Content "VERSION" -Raw).Trim()
}
if (-not $Version.StartsWith("v")) {
    $Version = "v$Version"
}

$goBin = "go"
if (-not (Get-Command go -ErrorAction SilentlyContinue) -and (Test-Path "C:\Program Files\Go\bin\go.exe")) {
    $goBin = "C:\Program Files\Go\bin\go.exe"
}

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"

New-Item -ItemType Directory -Force -Path "dist" | Out-Null
New-Item -ItemType Directory -Force -Path "cmd\godesk-setup\payload" | Out-Null

Write-Host "==> Compilando GoDesk.exe ($Version)..." -ForegroundColor Cyan
$appLdflags = "-s -w -H=windowsgui -X godesk/internal/updater.Version=$Version -X godesk/internal/updater.Repo=$Repo"
& $goBin build -trimpath -ldflags="$appLdflags" -o "dist\GoDesk.exe" ./cmd/godesk
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Copy-Item "dist\GoDesk.exe" "cmd\godesk-setup\payload\GoDesk.exe" -Force

Write-Host "==> Compilando instalador GoDesk-Setup.exe ($Version)..." -ForegroundColor Cyan
$setupLdflags = "-s -w -H=windowsgui -X main.AppVersion=$Version"
& $goBin build -tags setuppayload -trimpath -ldflags="$setupLdflags" -o "dist\GoDesk-Setup.exe" ./cmd/godesk-setup
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$hApp = (Get-FileHash "dist\GoDesk.exe" -Algorithm SHA256).Hash.ToLower()
$hSetup = (Get-FileHash "dist\GoDesk-Setup.exe" -Algorithm SHA256).Hash.ToLower()
@(
    "$hApp  GoDesk.exe"
    "$hSetup  GoDesk-Setup.exe"
) | Set-Content -Encoding Ascii "dist\SHA256SUMS.txt"

Write-Host "==> Build concluído em dist\:" -ForegroundColor Green
Get-ChildItem "dist" | Format-Table Name, Length, LastWriteTime
