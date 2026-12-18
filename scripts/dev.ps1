<#
.SYNOPSIS
    Starts Send-It local polyglot services (Rust guard-engine, Python ai-adjudicator, Go ingest-api, Go smtp-ingress, Next.js console).
.EXAMPLE
    .\scripts\dev.ps1 -WithDocker
#>
param(
    [switch]$WithDocker
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot

# 1. Load .env into current session (inherited by child processes)
$EnvFile = Join-Path $Root ".env"
if (Test-Path $EnvFile) {
    Write-Host "Loading environment variables from .env..." -ForegroundColor Cyan
    Get-Content $EnvFile | ForEach-Object {
        $line = $_.Trim()
        if ($line -and -not $line.StartsWith("#") -and $line.Contains("=")) {
            $idx = $line.IndexOf("=")
            $key = $line.Substring(0, $idx).Trim()
            $val = $line.Substring($idx + 1).Trim().Trim('"').Trim("'")
            if ($key) {
                [System.Environment]::SetEnvironmentVariable($key, $val, "Process")
            }
        }
    }
}

if (-not $env:SENDIT_ENV) {
    $env:SENDIT_ENV = "development"
}
if (-not $env:AI_ADJUDICATOR_URL) {
    $env:AI_ADJUDICATOR_URL = "http://127.0.0.1:8082"
}

if ($WithDocker) {
    Write-Host "Starting local Docker Compose infrastructure (Postgres, ClickHouse, Valkey, NATS, Rspamd, ClamAV, KumoMTA, Mailpit)..." -ForegroundColor Cyan
    docker compose -f "$Root\infra\docker-compose.yml" up -d
    if (-not $env:RSPAMD_URL) { $env:RSPAMD_URL = "http://127.0.0.1:11333" }
    if (-not $env:MAIL_DRIVER) { $env:MAIL_DRIVER = "kumomta" }
    if (-not $env:KUMOMTA_SMTP_ADDR) { $env:KUMOMTA_SMTP_ADDR = "127.0.0.1:2526" }
    if (-not $env:DATABASE_URL) { $env:DATABASE_URL = "postgres://sendit:sendit_dev_pass@127.0.0.1:5432/sendit?sslmode=disable" }
    if (-not $env:VALKEY_URL) { $env:VALKEY_URL = "redis://127.0.0.1:6379/0" }
    if (-not $env:NATS_URL) { $env:NATS_URL = "nats://127.0.0.1:4222" }
    if (-not $env:CLICKHOUSE_URL) { $env:CLICKHOUSE_URL = "http://127.0.0.1:8123" }
}

Write-Host "Launching Rust guard-engine (:8081)..." -ForegroundColor Green
Start-Process powershell -WorkingDirectory "$Root\services\rust\guard-engine" -ArgumentList "-NoExit", "-Command", "cargo run"

Write-Host "Launching Python ai-adjudicator (:8082)..." -ForegroundColor Green
Start-Process powershell -WorkingDirectory "$Root\services\python\ai-adjudicator" -ArgumentList "-NoExit", "-Command", "python -m uvicorn app:app --host 127.0.0.1 --port 8082"

Write-Host "Launching Go ingest-api (:8080)..." -ForegroundColor Green
Start-Process powershell -WorkingDirectory "$Root\services\go" -ArgumentList "-NoExit", "-Command", "go run ./cmd/ingest-api"

Write-Host "Launching Go smtp-ingress (:2525)..." -ForegroundColor Green
Start-Process powershell -WorkingDirectory "$Root\services\go" -ArgumentList "-NoExit", "-Command", "go run ./cmd/smtp-ingress"

Write-Host "Launching Next.js Console (:3000)..." -ForegroundColor Green
Start-Process powershell -WorkingDirectory "$Root\apps\web" -ArgumentList "-NoExit", "-Command", "pnpm dev"

Write-Host "Waiting for ingest-api /healthz..." -ForegroundColor Yellow
$ready = $false
for ($i = 0; $i -lt 15; $i++) {
    Start-Sleep -Seconds 1
    try {
        $resp = Invoke-RestMethod -Uri "http://127.0.0.1:8080/healthz" -TimeoutSec 2
        if ($resp.status -eq "ok") {
            $ready = $true
            break
        }
    } catch {}
}
if ($ready) {
    Write-Host "`nAll services healthy! Open http://localhost:3000 (Admin: /admin, Pricing: /pricing)" -ForegroundColor Cyan
} else {
    Write-Host "`nServices launched (still warming up). Check terminal windows and open http://localhost:3000" -ForegroundColor Yellow
}
