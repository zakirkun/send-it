-- Send-It Migration 005: Billing, FinOps, Governance, Compliance & Enterprise Audit

CREATE TABLE IF NOT EXISTS workspace_subscriptions (
    workspace_id      TEXT PRIMARY KEY,
    plan_code         TEXT NOT NULL DEFAULT 'free',
    currency          TEXT NOT NULL DEFAULT 'IDR',
    gateway           TEXT NOT NULL DEFAULT 'midtrans',
    status            TEXT NOT NULL DEFAULT 'active',
    emails_used_month INT NOT NULL DEFAULT 0,
    verifies_used     INT NOT NULL DEFAULT 0,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS billing_tax_profiles (
    workspace_id TEXT PRIMARY KEY,
    entity_name  TEXT NOT NULL,
    npwp         TEXT,
    is_pkp       BOOLEAN NOT NULL DEFAULT FALSE,
    address      TEXT NOT NULL DEFAULT '',
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS billing_spend_caps (
    workspace_id       TEXT PRIMARY KEY,
    currency           TEXT NOT NULL DEFAULT 'IDR',
    soft_alert_minor   BIGINT NOT NULL DEFAULT 0,
    hard_cap_minor     BIGINT NOT NULL DEFAULT 0,
    auto_pause_on_cap  BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS efaktur_invoices (
    id             TEXT PRIMARY KEY,
    workspace_id   TEXT NOT NULL,
    invoice_number TEXT NOT NULL UNIQUE,
    currency       TEXT NOT NULL DEFAULT 'IDR',
    subtotal_minor BIGINT NOT NULL,
    ppn_minor      BIGINT NOT NULL,
    total_minor    BIGINT NOT NULL,
    issued_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS governance_kill_switches (
    switch_key     TEXT PRIMARY KEY,
    enabled        BOOLEAN NOT NULL DEFAULT FALSE,
    reason         TEXT NOT NULL DEFAULT '',
    target_domains TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    updated_by     TEXT NOT NULL DEFAULT '',
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS governance_feature_flags (
    flag_key    TEXT PRIMARY KEY,
    enabled     BOOLEAN NOT NULL DEFAULT FALSE,
    rollout_pct INT NOT NULL DEFAULT 0,
    rules_json  JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_by  TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS governance_quota_overrides (
    workspace_id     TEXT PRIMARY KEY,
    daily_send_cap   INT NOT NULL,
    burst_per_second INT NOT NULL,
    max_batch_size   INT NOT NULL,
    ticket_ref       TEXT NOT NULL DEFAULT '',
    reason           TEXT NOT NULL DEFAULT '',
    expires_at       TIMESTAMPTZ NOT NULL,
    updated_by       TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS governance_approvals (
    id             TEXT PRIMARY KEY,
    action_type    TEXT NOT NULL,
    target_id      TEXT NOT NULL,
    requested_by   TEXT NOT NULL,
    approved_by    TEXT,
    status         TEXT NOT NULL DEFAULT 'pending',
    payload_json   JSONB NOT NULL DEFAULT '{}'::jsonb,
    reason         TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at    TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS governance_guard_rules (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    mode        TEXT NOT NULL DEFAULT 'shadow',
    action      TEXT NOT NULL DEFAULT 'quarantine',
    pattern     TEXT NOT NULL,
    enabled     BOOLEAN NOT NULL DEFAULT TRUE,
    created_by  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS compliance_kyc_records (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    company_name TEXT NOT NULL,
    npwp_number  TEXT,
    nib_number   TEXT,
    status       TEXT NOT NULL DEFAULT 'pending',
    reviewed_by  TEXT,
    notes        TEXT,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS compliance_dsar_requests (
    id                 TEXT PRIMARY KEY,
    workspace_id       TEXT NOT NULL,
    subject_email      TEXT NOT NULL,
    request_type       TEXT NOT NULL DEFAULT 'erasure',
    status             TEXT NOT NULL DEFAULT 'open',
    certificate_sha256 TEXT,
    fulfilled_by       TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    fulfilled_at       TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS compliance_legal_holds (
    id             TEXT PRIMARY KEY,
    workspace_id   TEXT NOT NULL,
    authority      TEXT NOT NULL,
    reference_code TEXT NOT NULL,
    reason         TEXT NOT NULL,
    active         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    lifted_at      TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS compliance_status_incidents (
    id                  TEXT PRIMARY KEY,
    title               TEXT NOT NULL,
    message             TEXT NOT NULL,
    severity            TEXT NOT NULL,
    status              TEXT NOT NULL DEFAULT 'investigating',
    affected_components TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at         TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS enterprise_audit_logs (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    actor        TEXT NOT NULL,
    action       TEXT NOT NULL,
    target       TEXT NOT NULL,
    detail       TEXT NOT NULL DEFAULT '',
    prev_hash    TEXT NOT NULL,
    entry_hash   TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_ws_created ON enterprise_audit_logs (workspace_id, created_at DESC);
