param(
    [Parameter(Mandatory = $true)]
    [string]$NewVersion
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$clean = $NewVersion.Trim().TrimStart("v", "V")
if ($clean -notmatch '^\d+\.\d+\.\d+$') {
    Write-Error "Versão inválida '$NewVersion'. Use formato SemVer, ex.: 0.2.1"
    exit 1
}

$gitBin = "git"
if (-not (Get-Command git -ErrorAction SilentlyContinue) -and (Test-Path "C:\Program Files\Git\cmd\git.exe")) {
    $gitBin = "C:\Program Files\Git\cmd\git.exe"
}

Set-Content -Path "VERSION" -Value $clean -Encoding Ascii
Write-Host "==> VERSION atualizado para $clean" -ForegroundColor Cyan

& $gitBin add VERSION
& $gitBin commit -m "release: v$clean"
& $gitBin push origin main

Write-Host "==> Push enviado! O GitHub Actions vai gerar a Release v$clean para Windows (x64/x86), macOS e Linux automaticamente." -ForegroundColor Green
