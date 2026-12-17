<#
.SYNOPSIS
    Cross-compiles static native Linux amd64 Go binaries for Send-It (ingest-api & smtp-ingress)
    ready to copy directly onto Ubuntu 24.04 / Debian 12 servers (no Docker required).
#>
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$OutDir = Join-Path $Root "dist\linux-amd64"
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

Push-Location (Join-Path $Root "services\go")
try {
    $env:CGO_ENABLED = "0"
    $env:GOOS = "linux"
    $env:GOARCH = "amd64"

    Write-Host "Building static Linux amd64 binary: sendit-ingest-api..." -ForegroundColor Cyan
    go build -trimpath -ldflags="-s -w" -o (Join-Path $OutDir "sendit-ingest-api") ./cmd/ingest-api
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "Building static Linux amd64 binary: sendit-smtp-ingress..." -ForegroundColor Cyan
    go build -trimpath -ldflags="-s -w" -o (Join-Path $OutDir "sendit-smtp-ingress") ./cmd/smtp-ingress
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Remove-Item Env:GOOS -ErrorAction SilentlyContinue
    Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
    Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
    Pop-Location
}

Write-Host "`nNative Linux amd64 binaries built in: $OutDir" -ForegroundColor Green
Get-ChildItem $OutDir | Select-Object Name, Length | Format-Table -AutoSize
