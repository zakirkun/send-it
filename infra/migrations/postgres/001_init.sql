-- Send-It Phase 0 Core PostgreSQL 17 Schema
-- Aligned with docs/ERD.md

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- 1. Organizations & Workspaces (Multi-Tenancy)
CREATE TABLE IF NOT EXISTS organizations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL,
    slug            TEXT NOT NULL UNIQUE,
    country_code    CHAR(2) NOT NULL DEFAULT 'ID',
    tax_id          TEXT,
    kyb_status      TEXT NOT NULL DEFAULT 'unverified'
                    CHECK (kyb_status IN ('unverified', 'pending', 'verified', 'rejected')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS workspaces (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    env             TEXT NOT NULL DEFAULT 'production'
                    CHECK (env IN ('production', 'staging', 'client')),
    data_region     TEXT NOT NULL DEFAULT 'ap-southeast-1',
    status          TEXT NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'throttled', 'suspended')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Hybrid MTA IP Pools & Streams
CREATE TABLE IF NOT EXISTS ip_pools (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                    TEXT NOT NULL UNIQUE,
    pool_type               TEXT NOT NULL
                            CHECK (pool_type IN ('shared_tx', 'shared_mkt', 'dedicated', 'probation_ses', 'failover_ses')),
    delivery_backend        TEXT NOT NULL CHECK (delivery_backend IN ('kumomta', 'aws_ses')),
    dedicated_workspace_id  UUID REFERENCES workspaces(id),
    region                  TEXT NOT NULL DEFAULT 'ap-southeast-1',
    is_active               BOOLEAN NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS message_streams (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id        UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    slug                TEXT NOT NULL,
    stream_type         TEXT NOT NULL CHECK (stream_type IN ('transactional', 'broadcast')),
    primary_ip_pool_id  UUID REFERENCES ip_pools(id),
    fallback_ip_pool_id UUID REFERENCES ip_pools(id),
    zero_body_retention BOOLEAN NOT NULL DEFAULT FALSE,
    track_opens         BOOLEAN NOT NULL DEFAULT FALSE,
    track_clicks        BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, slug)
);

-- 3. API & SMTP Keys
CREATE TABLE IF NOT EXISTS api_keys (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id    UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    stream_id       UUID REFERENCES message_streams(id) ON DELETE SET NULL,
    name            TEXT NOT NULL,
    key_prefix      TEXT NOT NULL,
    key_hash        TEXT NOT NULL UNIQUE,
    key_type        TEXT NOT NULL DEFAULT 'api' CHECK (key_type IN ('api', 'smtp')),
    scopes          TEXT[] NOT NULL DEFAULT ARRAY['emails:send', 'guard:check'],
    ip_allowlist    CIDR[],
    last_used_at    TIMESTAMPTZ,
    expires_at      TIMESTAMPTZ,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_api_keys_hash_active
    ON api_keys (key_hash) WHERE revoked_at IS NULL;

-- 4. Sending Domains & DKIM
CREATE TABLE IF NOT EXISTS sending_domains (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id        UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    domain_name         TEXT NOT NULL,
    return_path_domain  TEXT NOT NULL,
    tracking_domain     TEXT,
    spf_status          TEXT NOT NULL DEFAULT 'pending',
    dkim_status         TEXT NOT NULL DEFAULT 'pending',
    dmarc_status        TEXT NOT NULL DEFAULT 'missing',
    is_verified         BOOLEAN NOT NULL DEFAULT FALSE,
    last_dns_check_at   TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, domain_name)
);

-- 5. Send-It Guard: Trust Profiles, Policies, Suppressions & Quarantine
CREATE TABLE IF NOT EXISTS tenant_trust_profiles (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id                UUID NOT NULL UNIQUE REFERENCES workspaces(id) ON DELETE CASCADE,
    trust_score                 INT NOT NULL DEFAULT 20 CHECK (trust_score BETWEEN 0 AND 100),
    trust_tier                  TEXT NOT NULL DEFAULT 'T0' CHECK (trust_tier IN ('T0', 'T1', 'T2', 'T3', 'T4')),
    hourly_send_cap             INT NOT NULL DEFAULT 50,
    daily_send_cap              INT NOT NULL DEFAULT 150,
    rolling_7d_bounce_rate      NUMERIC(5,4) NOT NULL DEFAULT 0,
    rolling_7d_complaint_rate   NUMERIC(5,4) NOT NULL DEFAULT 0,
    guard_blocks_24h            INT NOT NULL DEFAULT 0,
    auto_frozen                 BOOLEAN NOT NULL DEFAULT FALSE,
    freeze_reason               TEXT,
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS guard_policies (
    id                              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id                    UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    stream_id                       UUID REFERENCES message_streams(id) ON DELETE CASCADE,
    guard_mode                      TEXT NOT NULL DEFAULT 'balanced'
                                    CHECK (guard_mode IN ('strict', 'balanced', 'monitor_only')),
    spam_block_threshold            NUMERIC(4,2) NOT NULL DEFAULT 8.00,
    spam_quarantine_threshold       NUMERIC(4,2) NOT NULL DEFAULT 5.50,
    ai_phish_block_threshold        NUMERIC(3,2) NOT NULL DEFAULT 0.80,
    ai_phish_quarantine_threshold   NUMERIC(3,2) NOT NULL DEFAULT 0.55,
    block_disposable_recipients     BOOLEAN NOT NULL DEFAULT TRUE,
    block_role_recipients           BOOLEAN NOT NULL DEFAULT FALSE,
    require_dmarc_alignment         BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at                      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS suppression_entries (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id        UUID REFERENCES workspaces(id) ON DELETE CASCADE,
    email_hash          TEXT NOT NULL,
    email_address       TEXT,
    stream_type         TEXT NOT NULL DEFAULT 'all' CHECK (stream_type IN ('all', 'transactional', 'broadcast')),
    reason              TEXT NOT NULL CHECK (reason IN ('hard_bounce', 'spam_complaint', 'unsubscribe', 'manual', 'spam_trap')),
    rfc_status_code     TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_suppression_workspace_email_stream
    ON suppression_entries (COALESCE(workspace_id, '00000000-0000-0000-0000-000000000000'::uuid), email_hash, stream_type);

-- 6. Messages & Quarantine Queue
CREATE TABLE IF NOT EXISTS messages (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id        UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    stream_id           UUID REFERENCES message_streams(id),
    idempotency_key     TEXT,
    from_address        TEXT NOT NULL,
    to_address          TEXT NOT NULL,
    subject             TEXT NOT NULL,
    guard_verdict       TEXT NOT NULL CHECK (guard_verdict IN ('pass', 'quarantine', 'block', 'suppressed')),
    guard_spam_score    NUMERIC(5,2) NOT NULL DEFAULT 0,
    guard_ai_phish_score NUMERIC(4,3) NOT NULL DEFAULT 0,
    delivery_backend    TEXT NOT NULL DEFAULT 'kumomta',
    current_status      TEXT NOT NULL DEFAULT 'accepted',
    tags                JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_messages_idempotency
    ON messages (workspace_id, idempotency_key) WHERE idempotency_key IS NOT NULL;

CREATE TABLE IF NOT EXISTS quarantine_queue (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id            UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    message_id              UUID NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    trigger_layer           TEXT NOT NULL,
    spam_score              NUMERIC(5,2) NOT NULL DEFAULT 0,
    ai_phish_score          NUMERIC(4,3) NOT NULL DEFAULT 0,
    ai_threat_category      TEXT,
    triggered_symbols       JSONB NOT NULL DEFAULT '[]'::jsonb,
    llm_adjudication_summary TEXT,
    status                  TEXT NOT NULL DEFAULT 'pending_review'
                            CHECK (status IN ('pending_review', 'released', 'blocked', 'expired')),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at             TIMESTAMPTZ
);

-- Seed default Hybrid MTA IP Pools
INSERT INTO ip_pools (name, pool_type, delivery_backend, region) VALUES
    ('pool_probation_ses', 'probation_ses', 'aws_ses', 'ap-southeast-1'),
    ('pool_tx_shared_warm', 'shared_tx', 'kumomta', 'ap-southeast-1'),
    ('pool_mkt_shared_warm', 'shared_mkt', 'kumomta', 'ap-southeast-1'),
    ('pool_failover_ses', 'failover_ses', 'aws_ses', 'ap-southeast-1')
ON CONFLICT (name) DO NOTHING;
