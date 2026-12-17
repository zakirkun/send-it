<#
.SYNOPSIS
    Starts Send-It Phase 0 local polyglot services (Rust guard-engine, Go ingest-api, Go smtp-ingress, Next.js console).
.EXAMPLE
    .\scripts\dev.ps1
#>
param(
    [switch]$WithDocker
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot

if ($WithDocker) {
    Write-Host "Starting local Docker Compose infrastructure (Postgres, ClickHouse, Valkey, NATS, Rspamd, KumoMTA, Mailpit)..." -ForegroundColor Cyan
    docker compose -f "$Root\infra\docker-compose.yml" up -d
}

Write-Host "Launching Rust guard-engine (:8081)..." -ForegroundColor Green
Start-Process powershell -ArgumentList "-NoExit", "-Command", "cd '$Root\services\rust\guard-engine'; cargo run"

Write-Host "Launching Go ingest-api (:8080)..." -ForegroundColor Green
Start-Process powershell -ArgumentList "-NoExit", "-Command", "cd '$Root\services\go'; go run ./cmd/ingest-api"

Write-Host "Launching Go smtp-ingress (:2525)..." -ForegroundColor Green
Start-Process powershell -ArgumentList "-NoExit", "-Command", "cd '$Root\services\go'; go run ./cmd/smtp-ingress"

Write-Host "Launching Next.js Console (:3000)..." -ForegroundColor Green
Start-Process powershell -ArgumentList "-NoExit", "-Command", "cd '$Root\apps\web'; pnpm dev"

Write-Host "`nAll services launched! Open http://localhost:3000" -ForegroundColor Cyan
