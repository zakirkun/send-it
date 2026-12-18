-- Send-It Migration 002: Customer Portal, Internal Admin Auth, Dynamic RBAC & Menus

CREATE TABLE IF NOT EXISTS customer_users (
    id                  TEXT PRIMARY KEY,
    workspace_id        TEXT NOT NULL,
    email               TEXT NOT NULL UNIQUE,
    full_name           TEXT NOT NULL,
    role                TEXT NOT NULL DEFAULT 'owner',
    password_hash       TEXT NOT NULL,
    password_salt       TEXT NOT NULL,
    mfa_enabled         BOOLEAN NOT NULL DEFAULT FALSE,
    pending_totp_secret TEXT,
    totp_secret         TEXT,
    last_totp_step      BIGINT NOT NULL DEFAULT -1,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS customer_sessions (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES customer_users(id) ON DELETE CASCADE,
    workspace_id TEXT NOT NULL,
    email        TEXT NOT NULL,
    role         TEXT NOT NULL,
    scopes       TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    token_hash   TEXT NOT NULL UNIQUE,
    revoked      BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at   TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS workspace_team_members (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    email        TEXT NOT NULL,
    full_name    TEXT NOT NULL DEFAULT '',
    role         TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'active',
    invited_by   TEXT,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, email)
);

CREATE TABLE IF NOT EXISTS email_templates (
    id                TEXT PRIMARY KEY,
    workspace_id      TEXT NOT NULL,
    slug              TEXT NOT NULL,
    name              TEXT NOT NULL,
    category          TEXT NOT NULL DEFAULT 'transactional',
    default_locale    TEXT NOT NULL DEFAULT 'en',
    published_version INT NOT NULL DEFAULT 0,
    versions_json     JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, slug)
);

CREATE TABLE IF NOT EXISTS sandbox_messages (
    id              TEXT PRIMARY KEY,
    workspace_id    TEXT NOT NULL,
    stream_slug     TEXT NOT NULL,
    from_address    TEXT NOT NULL,
    to_addresses    TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    subject         TEXT NOT NULL,
    html_body       TEXT NOT NULL DEFAULT '',
    text_body       TEXT NOT NULL DEFAULT '',
    headers_json    JSONB NOT NULL DEFAULT '{}'::jsonb,
    guard_verdict   TEXT NOT NULL DEFAULT 'pass',
    spam_score      NUMERIC(5,2) NOT NULL DEFAULT 0,
    ai_phish_score  NUMERIC(4,3) NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sandbox_ws_created ON sandbox_messages (workspace_id, created_at DESC);

CREATE TABLE IF NOT EXISTS scheduled_emails (
    id                  TEXT PRIMARY KEY,
    workspace_id        TEXT NOT NULL,
    stream_slug         TEXT NOT NULL DEFAULT 'tx-default',
    from_address        TEXT NOT NULL,
    to_addresses        TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    subject             TEXT NOT NULL DEFAULT '',
    html_body           TEXT NOT NULL DEFAULT '',
    text_body           TEXT NOT NULL DEFAULT '',
    template_id         TEXT,
    locale              TEXT,
    variables_json      JSONB NOT NULL DEFAULT '{}'::jsonb,
    zero_body_retention BOOLEAN NOT NULL DEFAULT FALSE,
    send_at             TIMESTAMPTZ NOT NULL,
    status              TEXT NOT NULL DEFAULT 'scheduled'
                        CHECK (status IN ('scheduled', 'dispatching', 'dispatched', 'cancelled', 'failed', 'blocked')),
    message_id          TEXT,
    error_detail        TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_scheduled_due ON scheduled_emails (status, send_at) WHERE status = 'scheduled';

CREATE TABLE IF NOT EXISTS message_activities (
    message_id          TEXT PRIMARY KEY,
    workspace_id        TEXT NOT NULL,
    stream_slug         TEXT NOT NULL,
    from_address        TEXT NOT NULL,
    to_addresses        TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    subject             TEXT NOT NULL,
    html_preview        TEXT NOT NULL DEFAULT '',
    text_preview        TEXT NOT NULL DEFAULT '',
    zero_body_retention BOOLEAN NOT NULL DEFAULT FALSE,
    timeline_json       JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Internal Platform Admin Auth & Dynamic RBAC
CREATE TABLE IF NOT EXISTS admin_users (
    id                   TEXT PRIMARY KEY,
    email                TEXT NOT NULL UNIQUE,
    full_name            TEXT NOT NULL,
    password_hash        TEXT NOT NULL,
    password_salt        TEXT NOT NULL,
    role_ids             TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    deny_permissions     TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    mfa_enabled          BOOLEAN NOT NULL DEFAULT TRUE,
    totp_secret          TEXT NOT NULL,
    last_login_totp_step BIGINT NOT NULL DEFAULT -1,
    last_step_up_step    BIGINT NOT NULL DEFAULT -1,
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    failed_logins        INT NOT NULL DEFAULT 0,
    locked_until         TIMESTAMPTZ,
    last_login_at        TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS admin_sessions (
    id              TEXT PRIMARY KEY,
    admin_user_id   TEXT NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    admin_email     TEXT NOT NULL,
    token_hash      TEXT NOT NULL UNIQUE,
    ip_address      TEXT NOT NULL DEFAULT '',
    user_agent      TEXT NOT NULL DEFAULT '',
    mfa_verified    BOOLEAN NOT NULL DEFAULT FALSE,
    mfa_verified_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked         BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS admin_roles (
    id          TEXT PRIMARY KEY,
    slug        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    permissions TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    is_system   BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS admin_menus (
    id                  TEXT PRIMARY KEY,
    menu_key            TEXT NOT NULL UNIQUE,
    label               TEXT NOT NULL,
    group_label         TEXT NOT NULL,
    icon                TEXT NOT NULL DEFAULT 'shield',
    route               TEXT NOT NULL,
    sort_order          INT NOT NULL DEFAULT 100,
    required_permission TEXT NOT NULL,
    step_up_mfa         BOOLEAN NOT NULL DEFAULT FALSE,
    enabled             BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS admin_security_policies (
    id                      TEXT PRIMARY KEY DEFAULT 'default',
    require_mfa_for_login   BOOLEAN NOT NULL DEFAULT TRUE,
    require_step_up_mfa     BOOLEAN NOT NULL DEFAULT TRUE,
    step_up_window_minutes  INT NOT NULL DEFAULT 15,
    ip_allowlist_cidrs      TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS admin_passkeys (
    id            TEXT PRIMARY KEY,
    admin_email   TEXT NOT NULL,
    label         TEXT NOT NULL,
    credential_id TEXT NOT NULL UNIQUE,
    public_key    BYTEA,
    sign_count    BIGINT NOT NULL DEFAULT 0,
    transports    TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS admin_impersonations (
    id                  TEXT PRIMARY KEY,
    admin_email         TEXT NOT NULL,
    target_workspace_id TEXT NOT NULL,
    ticket_ref          TEXT NOT NULL,
    reason              TEXT NOT NULL,
    read_only           BOOLEAN NOT NULL DEFAULT TRUE,
    expires_at          TIMESTAMPTZ NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
