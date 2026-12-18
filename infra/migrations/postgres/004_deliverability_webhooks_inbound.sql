-- Send-It Migration 004: Dedicated IPs, Deliverability Telemetry, Webhooks & Inbound

CREATE TABLE IF NOT EXISTS ip_addresses (
    ip_address   TEXT PRIMARY KEY,
    pool_name    TEXT NOT NULL,
    workspace_id TEXT NOT NULL DEFAULT '',
    region       TEXT NOT NULL DEFAULT 'ap-southeast-1',
    status       TEXT NOT NULL DEFAULT 'warm',
    warmup_json  JSONB,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_ip_addresses_ws ON ip_addresses (workspace_id);

CREATE TABLE IF NOT EXISTS deliverability_feedback (
    id              TEXT PRIMARY KEY,
    workspace_id    TEXT NOT NULL,
    recipient       TEXT NOT NULL,
    isp             TEXT NOT NULL,
    smtp_code       TEXT NOT NULL,
    bounce_category TEXT NOT NULL,
    recorded_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS dmarc_rua_reports (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    report_id    TEXT NOT NULL,
    org_name     TEXT NOT NULL,
    domain       TEXT NOT NULL,
    total_count  INT NOT NULL DEFAULT 0,
    pass_count   INT NOT NULL DEFAULT 0,
    fail_count   INT NOT NULL DEFAULT 0,
    received_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, report_id)
);

CREATE TABLE IF NOT EXISTS webhook_endpoints (
    id                TEXT PRIMARY KEY,
    workspace_id      TEXT NOT NULL,
    url               TEXT NOT NULL,
    signing_secret    TEXT NOT NULL,
    subscribed_events TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    is_active         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_webhook_endpoints_ws ON webhook_endpoints (workspace_id);

CREATE TABLE IF NOT EXISTS webhook_deliveries (
    id             TEXT PRIMARY KEY,
    workspace_id   TEXT NOT NULL,
    endpoint_id    TEXT NOT NULL,
    endpoint_url   TEXT NOT NULL,
    event_type     TEXT NOT NULL,
    payload_json   JSONB NOT NULL,
    status         TEXT NOT NULL DEFAULT 'pending',
    attempts       INT NOT NULL DEFAULT 0,
    last_http_code INT NOT NULL DEFAULT 0,
    last_error     TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_ws ON webhook_deliveries (workspace_id, created_at DESC);

CREATE TABLE IF NOT EXISTS inbound_routes (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    pattern      TEXT NOT NULL,
    webhook_url  TEXT NOT NULL,
    active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS inbound_messages (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    from_address TEXT NOT NULL,
    to_addresses TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    subject      TEXT NOT NULL DEFAULT '',
    text_body    TEXT NOT NULL DEFAULT '',
    html_body    TEXT NOT NULL DEFAULT '',
    received_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
