param(
    [string]$Version = "",
    [string]$Repo = "carlosegomesdev/godesk",
    # Built-in GoDesk server (cmd/godesk-server); defaults to the env vars of the same name.
    [string]$RendezvousServer = $env:GODESK_RENDEZVOUS_SERVER,
    [string]$ServerKey = $env:GODESK_SERVER_KEY,
    # 12/12/2026 Carlos Batista - AmetDesk em modo Amet (internal/rendezvous/amet.go): "1" liga.
    # Exige o servidor do Amet e a chave dele (sem isso o app cairia no servidor publico).
    [string]$ModoAmet = $env:GODESK_MODO_AMET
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
New-Item -ItemType Directory -Force -Path "dist" | Out-Null
New-Item -ItemType Directory -Force -Path "cmd\godesk-setup\payload" | Out-Null

$rvFlags = ""
if ($RendezvousServer) { $rvFlags += " -X godesk/internal/rendezvous.DefaultRendezvousServer=$RendezvousServer" }
if ($ServerKey) { $rvFlags += " -X godesk/internal/rendezvous.DefaultServerPublicKey=$ServerKey" }
if ($ModoAmet -eq "1") {
    if (-not $RendezvousServer -or -not $ServerKey) {
        throw "Modo Amet exige GODESK_RENDEZVOUS_SERVER (servidor do Amet) e GODESK_SERVER_KEY (chave publica dele)."
    }
    $rvFlags += " -X godesk/internal/rendezvous.ModoAmet=1"
    if ($Repo -eq "carlosegomesdev/godesk") {
        Write-Warning "Modo Amet com o repositorio publico do GoDesk: a atualizacao automatica fica desativada no AmetDesk."
    }
}

$winAppFlags = "-s -w -H=windowsgui -X godesk/internal/updater.Version=$Version -X godesk/internal/updater.Repo=$Repo$rvFlags"
$unixAppFlags = "-s -w -X godesk/internal/updater.Version=$Version -X godesk/internal/updater.Repo=$Repo$rvFlags"
$setupFlags = "-s -w -H=windowsgui -X main.AppVersion=$Version"

Write-Host "==> [1/4] Windows 64-bit (x64)..." -ForegroundColor Cyan
$env:GOOS = "windows"; $env:GOARCH = "amd64"
& $goBin build -trimpath -ldflags="$winAppFlags" -o "dist\GoDesk-windows-x64.exe" ./cmd/godesk
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Copy-Item "dist\GoDesk-windows-x64.exe" "dist\GoDesk.exe" -Force
Copy-Item "dist\GoDesk-windows-x64.exe" "cmd\godesk-setup\payload\GoDesk.exe" -Force
& $goBin build -tags setuppayload -trimpath -ldflags="$setupFlags" -o "dist\GoDesk-Setup-x64.exe" ./cmd/godesk-setup
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Copy-Item "dist\GoDesk-Setup-x64.exe" "dist\GoDesk-Setup.exe" -Force

Write-Host "==> [2/4] Windows 32-bit (x86)..." -ForegroundColor Cyan
$env:GOOS = "windows"; $env:GOARCH = "386"
& $goBin build -trimpath -ldflags="$winAppFlags" -o "dist\GoDesk-windows-x86.exe" ./cmd/godesk
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Copy-Item "dist\GoDesk-windows-x86.exe" "cmd\godesk-setup\payload\GoDesk.exe" -Force
& $goBin build -tags setuppayload -trimpath -ldflags="$setupFlags" -o "dist\GoDesk-Setup-x86.exe" ./cmd/godesk-setup
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "==> [3/4] macOS (amd64 & arm64)..." -ForegroundColor Cyan
$env:GOOS = "darwin"; $env:GOARCH = "amd64"
& $goBin build -trimpath -ldflags="$unixAppFlags" -o "dist\godesk-macos-amd64" ./cmd/godesk
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
$env:GOOS = "darwin"; $env:GOARCH = "arm64"
& $goBin build -trimpath -ldflags="$unixAppFlags" -o "dist\godesk-macos-arm64" ./cmd/godesk
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "==> [4/4] Linux (amd64 & arm64)..." -ForegroundColor Cyan
$env:GOOS = "linux"; $env:GOARCH = "amd64"
& $goBin build -trimpath -ldflags="$unixAppFlags" -o "dist\godesk-linux-amd64" ./cmd/godesk
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
$env:GOOS = "linux"; $env:GOARCH = "arm64"
& $goBin build -trimpath -ldflags="$unixAppFlags" -o "dist\godesk-linux-arm64" ./cmd/godesk
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "==> [5/5] Servidor GoDesk (linux amd64 & arm64)..." -ForegroundColor Cyan
$env:GOOS = "linux"; $env:GOARCH = "amd64"
& $goBin build -trimpath -ldflags="-s -w" -o "dist\godesk-server-linux-amd64" ./cmd/godesk-server
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
$env:GOOS = "linux"; $env:GOARCH = "arm64"
& $goBin build -trimpath -ldflags="-s -w" -o "dist\godesk-server-linux-arm64" ./cmd/godesk-server
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$artifacts = @(
    "GoDesk-Setup.exe",
    "GoDesk-Setup-x64.exe",
    "GoDesk-Setup-x86.exe",
    "GoDesk.exe",
    "GoDesk-windows-x64.exe",
    "GoDesk-windows-x86.exe",
    "godesk-macos-amd64",
    "godesk-macos-arm64",
    "godesk-linux-amd64",
    "godesk-linux-arm64",
    "godesk-server-linux-amd64",
    "godesk-server-linux-arm64"
)
$sums = foreach ($name in $artifacts) {
    $h = (Get-FileHash "dist\$name" -Algorithm SHA256).Hash.ToLower()
    "$h  $name"
}
$sums | Set-Content -Encoding Ascii "dist\SHA256SUMS.txt"

Write-Host "==> Build multiplataforma concluído em dist\:" -ForegroundColor Green
Get-ChildItem "dist" | Where-Object { $artifacts -contains $_.Name -or $_.Name -eq "SHA256SUMS.txt" } | Format-Table Name, Length, LastWriteTime
