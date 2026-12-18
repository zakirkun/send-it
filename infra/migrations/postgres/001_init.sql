-- Send-It Migration 001: Core Multi-Tenant & Delivery Schema (PostgreSQL 17)
-- Aligned with docs/ERD.md and Go/Rust prefixed/UUIDv7 string IDs (S5-02)

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Migration tracking table used by the automated Go migration runner
CREATE TABLE IF NOT EXISTS schema_migrations (
    version     TEXT PRIMARY KEY,
    applied_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 1. Organizations & Workspaces (Multi-Tenancy)
CREATE TABLE IF NOT EXISTS organizations (
    id              TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    name            TEXT NOT NULL,
    slug            TEXT NOT NULL UNIQUE,
    country_code    CHAR(2) NOT NULL DEFAULT 'ID',
    tax_id          TEXT,
    kyb_status      TEXT NOT NULL DEFAULT 'unverified'
                    CHECK (kyb_status IN ('unverified', 'pending', 'verified', 'rejected')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS workspaces (
    id              TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    organization_id TEXT REFERENCES organizations(id) ON DELETE CASCADE,
    parent_ws_id    TEXT,
    name            TEXT NOT NULL,
    env             TEXT NOT NULL DEFAULT 'production'
                    CHECK (env IN ('production', 'staging', 'client', 'sandbox')),
    data_region     TEXT NOT NULL DEFAULT 'ap-southeast-1',
    daily_quota_cap INT NOT NULL DEFAULT 10000,
    status          TEXT NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'throttled', 'suspended')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_workspaces_org ON workspaces (organization_id);

-- 2. Hybrid MTA IP Pools & Streams
CREATE TABLE IF NOT EXISTS ip_pools (
    id                      TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    name                    TEXT NOT NULL UNIQUE,
    pool_type               TEXT NOT NULL
                            CHECK (pool_type IN ('shared_tx', 'shared_mkt', 'dedicated', 'probation_ses', 'failover_ses')),
    delivery_backend        TEXT NOT NULL CHECK (delivery_backend IN ('kumomta', 'aws_ses', 'postfix', 'direct_mx')),
    dedicated_workspace_id  TEXT REFERENCES workspaces(id) ON DELETE SET NULL,
    region                  TEXT NOT NULL DEFAULT 'ap-southeast-1',
    is_active               BOOLEAN NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS message_streams (
    id                  TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    workspace_id        TEXT NOT NULL,
    slug                TEXT NOT NULL,
    name                TEXT NOT NULL DEFAULT '',
    stream_type         TEXT NOT NULL CHECK (stream_type IN ('transactional', 'broadcast')),
    primary_ip_pool_id  TEXT REFERENCES ip_pools(id) ON DELETE SET NULL,
    fallback_ip_pool_id TEXT REFERENCES ip_pools(id) ON DELETE SET NULL,
    zero_body_retention BOOLEAN NOT NULL DEFAULT FALSE,
    track_opens         BOOLEAN NOT NULL DEFAULT FALSE,
    track_clicks        BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, slug)
);

-- 3. API & SMTP Keys
CREATE TABLE IF NOT EXISTS api_keys (
    id              TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    workspace_id    TEXT NOT NULL,
    stream_id       TEXT,
    name            TEXT NOT NULL,
    key_prefix      TEXT NOT NULL,
    key_hash        TEXT NOT NULL UNIQUE,
    key_type        TEXT NOT NULL DEFAULT 'api' CHECK (key_type IN ('api', 'smtp')),
    trust_tier      TEXT NOT NULL DEFAULT 'T0',
    scopes          TEXT[] NOT NULL DEFAULT ARRAY['emails:send', 'guard:check'],
    ip_allowlist    TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    last_used_at    TIMESTAMPTZ,
    expires_at      TIMESTAMPTZ,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_api_keys_hash_active
    ON api_keys (key_hash) WHERE revoked_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_api_keys_workspace ON api_keys (workspace_id);

-- 4. Sending Domains & DKIM
CREATE TABLE IF NOT EXISTS sending_domains (
    id                      TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    workspace_id            TEXT NOT NULL,
    domain_name             TEXT NOT NULL,
    stream_purpose          TEXT NOT NULL DEFAULT 'transactional',
    use_case_notes          TEXT,
    return_path_domain      TEXT NOT NULL,
    tracking_domain         TEXT,
    dkim_selector           TEXT NOT NULL DEFAULT 's1',
    dkim_public_key         TEXT,
    dkim_private_key_enc    TEXT,
    rotation_selector       TEXT NOT NULL DEFAULT 's2',
    rotation_public_key     TEXT,
    rotation_private_key_enc TEXT,
    verification_token      TEXT,
    ownership_verified      BOOLEAN NOT NULL DEFAULT FALSE,
    spf_status              TEXT NOT NULL DEFAULT 'pending',
    dkim_status             TEXT NOT NULL DEFAULT 'pending',
    dmarc_status            TEXT NOT NULL DEFAULT 'missing',
    dmarc_policy            TEXT,
    mx_valid                BOOLEAN NOT NULL DEFAULT FALSE,
    is_verified             BOOLEAN NOT NULL DEFAULT FALSE,
    onboarding_status       TEXT NOT NULL DEFAULT 'draft_dns_pending',
    assigned_pool           TEXT NOT NULL DEFAULT 'pool_probation_ses',
    reviewed_by             TEXT,
    review_notes            TEXT,
    rejection_reason        TEXT,
    records_json            JSONB NOT NULL DEFAULT '[]'::jsonb,
    history_json            JSONB NOT NULL DEFAULT '[]'::jsonb,
    last_dns_check_at       TIMESTAMPTZ,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, domain_name)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_sending_domains_approved_unique
    ON sending_domains (LOWER(domain_name)) WHERE onboarding_status = 'approved_live';

-- 5. Send-It Guard: Trust Profiles, Policies, Suppressions & Quarantine
CREATE TABLE IF NOT EXISTS tenant_trust_profiles (
    workspace_id                TEXT PRIMARY KEY,
    trust_score                 INT NOT NULL DEFAULT 20 CHECK (trust_score BETWEEN 0 AND 100),
    trust_tier                  TEXT NOT NULL DEFAULT 'T0' CHECK (trust_tier IN ('T0', 'T1', 'T2', 'T3', 'T4')),
    hourly_send_cap             INT NOT NULL DEFAULT 50,
    daily_send_cap              INT NOT NULL DEFAULT 150,
    rolling_7d_bounce_rate      NUMERIC(5,4) NOT NULL DEFAULT 0,
    rolling_7d_complaint_rate   NUMERIC(5,4) NOT NULL DEFAULT 0,
    guard_blocks_24h            INT NOT NULL DEFAULT 0,
    hard_blocks_10m             INT NOT NULL DEFAULT 0,
    recent_block_times          JSONB NOT NULL DEFAULT '[]'::jsonb,
    auto_frozen                 BOOLEAN NOT NULL DEFAULT FALSE,
    admin_frozen                BOOLEAN NOT NULL DEFAULT FALSE,
    freeze_reason               TEXT,
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS guard_policies (
    id                              TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    workspace_id                    TEXT NOT NULL,
    stream_id                       TEXT NOT NULL DEFAULT '',
    guard_mode                      TEXT NOT NULL DEFAULT 'balanced'
                                    CHECK (guard_mode IN ('strict', 'balanced', 'monitor_only')),
    spam_block_threshold            NUMERIC(4,2) NOT NULL DEFAULT 8.00,
    spam_quarantine_threshold       NUMERIC(4,2) NOT NULL DEFAULT 5.50,
    ai_phish_block_threshold        NUMERIC(3,2) NOT NULL DEFAULT 0.80,
    ai_phish_quarantine_threshold   NUMERIC(3,2) NOT NULL DEFAULT 0.55,
    block_disposable_recipients     BOOLEAN NOT NULL DEFAULT TRUE,
    block_role_recipients           BOOLEAN NOT NULL DEFAULT FALSE,
    require_dmarc_alignment         BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at                      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, stream_id)
);

CREATE TABLE IF NOT EXISTS suppression_entries (
    id                  TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    workspace_id        TEXT NOT NULL DEFAULT 'global',
    email_hash          TEXT NOT NULL,
    email_address       TEXT,
    stream_type         TEXT NOT NULL DEFAULT 'all' CHECK (stream_type IN ('all', 'transactional', 'broadcast')),
    reason              TEXT NOT NULL,
    rfc_status_code     TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, email_hash, stream_type)
);

CREATE INDEX IF NOT EXISTS idx_suppression_email ON suppression_entries (workspace_id, LOWER(email_address));

-- 6. Messages & Quarantine Queue
CREATE TABLE IF NOT EXISTS messages (
    id                      TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    workspace_id            TEXT NOT NULL,
    stream_slug             TEXT NOT NULL DEFAULT 'tx-default',
    idempotency_key         TEXT,
    from_address            TEXT NOT NULL,
    to_addresses            TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    subject                 TEXT NOT NULL,
    guard_verdict           TEXT NOT NULL CHECK (guard_verdict IN ('pass', 'quarantine', 'block', 'suppressed')),
    guard_spam_score        NUMERIC(5,2) NOT NULL DEFAULT 0,
    guard_ai_phish_score    NUMERIC(4,3) NOT NULL DEFAULT 0,
    ai_threat_category      TEXT NOT NULL DEFAULT 'clean',
    delivery_backend        TEXT NOT NULL DEFAULT 'kumomta',
    current_status          TEXT NOT NULL DEFAULT 'accepted',
    zero_body_retention     BOOLEAN NOT NULL DEFAULT FALSE,
    tags                    JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_messages_idempotency
    ON messages (workspace_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND idempotency_key <> '';
CREATE INDEX IF NOT EXISTS idx_messages_ws_created ON messages (workspace_id, created_at DESC);

CREATE TABLE IF NOT EXISTS message_idempotency (
    workspace_id    TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    message_id      TEXT NOT NULL,
    response_json   JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (workspace_id, idempotency_key)
);

CREATE TABLE IF NOT EXISTS quarantine_queue (
    id                       TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    workspace_id             TEXT NOT NULL,
    message_id               TEXT NOT NULL,
    stream_slug              TEXT NOT NULL DEFAULT 'tx-default',
    from_address             TEXT NOT NULL DEFAULT '',
    to_addresses             TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    subject                  TEXT NOT NULL DEFAULT '',
    html_body                TEXT NOT NULL DEFAULT '',
    text_body                TEXT NOT NULL DEFAULT '',
    headers_json             JSONB NOT NULL DEFAULT '{}'::jsonb,
    trigger_layer            TEXT NOT NULL DEFAULT '',
    spam_score               NUMERIC(5,2) NOT NULL DEFAULT 0,
    ai_phish_score           NUMERIC(4,3) NOT NULL DEFAULT 0,
    ai_threat_category       TEXT NOT NULL DEFAULT 'clean',
    triggered_symbols        JSONB NOT NULL DEFAULT '[]'::jsonb,
    llm_adjudication_summary TEXT,
    status                   TEXT NOT NULL DEFAULT 'pending_review'
                             CHECK (status IN ('pending_review', 'released', 'blocked', 'expired')),
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at              TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_quarantine_ws_status ON quarantine_queue (workspace_id, status, created_at DESC);

-- Seed default Hybrid MTA IP Pools
INSERT INTO ip_pools (name, pool_type, delivery_backend, region) VALUES
    ('pool_probation_ses', 'probation_ses', 'aws_ses', 'ap-southeast-1'),
    ('pool_tx_shared_warm', 'shared_tx', 'kumomta', 'ap-southeast-1'),
    ('pool_mkt_shared_warm', 'shared_mkt', 'kumomta', 'ap-southeast-1'),
    ('pool_failover_ses', 'failover_ses', 'aws_ses', 'ap-southeast-1')
ON CONFLICT (name) DO NOTHING;
