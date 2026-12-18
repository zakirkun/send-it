<#
.SYNOPSIS
    Cross-compiles static native Linux amd64 binaries for Send-It (Go ingest-api & smtp-ingress,
    plus optional Rust guard-engine via -WithRust) ready for Ubuntu 24.04 / Debian 12 servers.
.EXAMPLE
    .\scripts\build-linux.ps1
    .\scripts\build-linux.ps1 -WithRust
#>
param(
    [switch]$WithRust
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$OutDir = Join-Path $Root "dist\linux-amd64"
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

# Preserve caller's existing Go cross-compile env vars
$prevGOOS = $env:GOOS
$prevGOARCH = $env:GOARCH
$prevCGO = $env:CGO_ENABLED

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
    if ($null -eq $prevGOOS) { Remove-Item Env:GOOS -ErrorAction SilentlyContinue } else { $env:GOOS = $prevGOOS }
    if ($null -eq $prevGOARCH) { Remove-Item Env:GOARCH -ErrorAction SilentlyContinue } else { $env:GOARCH = $prevGOARCH }
    if ($null -eq $prevCGO) { Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue } else { $env:CGO_ENABLED = $prevCGO }
    Pop-Location
}

if ($WithRust) {
    Push-Location (Join-Path $Root "services\rust\guard-engine")
    try {
        Write-Host "Cross-compiling Rust guard-engine for x86_64-unknown-linux-musl..." -ForegroundColor Cyan
        cargo build --release --target x86_64-unknown-linux-musl
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        Copy-Item "target\x86_64-unknown-linux-musl\release\guard-engine" (Join-Path $OutDir "sendit-guard-engine") -Force
    } finally {
        Pop-Location
    }
}

Write-Host "`nNative Linux amd64 binaries built in: $OutDir" -ForegroundColor Green
Get-ChildItem $OutDir | Select-Object Name, Length | Format-Table -AutoSize
