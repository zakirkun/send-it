-- Send-It Migration 003: Audiences, Campaigns, Engagement, Preferences, Alerts & Automations

CREATE TABLE IF NOT EXISTS audiences (
    id               TEXT PRIMARY KEY,
    workspace_id     TEXT NOT NULL,
    name             TEXT NOT NULL,
    physical_address TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_audiences_ws ON audiences (workspace_id);

CREATE TABLE IF NOT EXISTS contacts (
    id             TEXT PRIMARY KEY,
    workspace_id   TEXT NOT NULL,
    audience_id    TEXT NOT NULL REFERENCES audiences(id) ON DELETE CASCADE,
    email          TEXT NOT NULL,
    first_name     TEXT,
    last_name      TEXT,
    consent_status TEXT NOT NULL DEFAULT 'subscribed',
    consent_basis  TEXT NOT NULL DEFAULT 'explicit_opt_in',
    attributes     JSONB NOT NULL DEFAULT '{}'::jsonb,
    erased_at      TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (audience_id, email)
);
CREATE INDEX IF NOT EXISTS idx_contacts_ws_email ON contacts (workspace_id, LOWER(email));

CREATE TABLE IF NOT EXISTS campaigns (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    audience_id  TEXT NOT NULL,
    name         TEXT NOT NULL,
    from_address TEXT NOT NULL,
    subject      TEXT NOT NULL,
    html_body    TEXT NOT NULL DEFAULT '',
    text_body    TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'draft',
    ab_test_json JSONB,
    stats_json   JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at      TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS preference_topics (
    id             TEXT PRIMARY KEY,
    workspace_id   TEXT NOT NULL,
    slug           TEXT NOT NULL,
    name           TEXT NOT NULL,
    name_id        TEXT NOT NULL DEFAULT '',
    description    TEXT NOT NULL DEFAULT '',
    description_id TEXT NOT NULL DEFAULT '',
    default_opt_in BOOLEAN NOT NULL DEFAULT TRUE,
    UNIQUE (workspace_id, slug)
);

CREATE TABLE IF NOT EXISTS subscriber_preferences (
    workspace_id      TEXT NOT NULL,
    email             TEXT NOT NULL,
    subscribed_topics JSONB NOT NULL DEFAULT '{}'::jsonb,
    paused_until      TIMESTAMPTZ,
    unsubscribed_all  BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (workspace_id, email)
);

CREATE TABLE IF NOT EXISTS contact_engagements (
    workspace_id   TEXT NOT NULL,
    email          TEXT NOT NULL,
    emails_sent    INT NOT NULL DEFAULT 0,
    emails_opened  INT NOT NULL DEFAULT 0,
    emails_clicked INT NOT NULL DEFAULT 0,
    score          INT NOT NULL DEFAULT 50,
    tier           TEXT NOT NULL DEFAULT 'Warm',
    auto_sunsetted BOOLEAN NOT NULL DEFAULT FALSE,
    last_opened_at TIMESTAMPTZ,
    timeline_json  JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (workspace_id, email)
);

CREATE TABLE IF NOT EXISTS sunset_policies (
    workspace_id           TEXT PRIMARY KEY,
    enabled                BOOLEAN NOT NULL DEFAULT FALSE,
    inactive_days          INT NOT NULL DEFAULT 90,
    min_sends_without_open INT NOT NULL DEFAULT 5,
    action                 TEXT NOT NULL DEFAULT 'suppress',
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS workspace_alert_rules (
    id               TEXT PRIMARY KEY,
    workspace_id     TEXT NOT NULL,
    name             TEXT NOT NULL,
    trigger_type     TEXT NOT NULL,
    threshold        NUMERIC(10,2) NOT NULL DEFAULT 0,
    channel          TEXT NOT NULL DEFAULT 'slack',
    destination      TEXT NOT NULL,
    enabled          BOOLEAN NOT NULL DEFAULT TRUE,
    cooldown_minutes INT NOT NULL DEFAULT 15,
    last_fired_at    TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS workspace_alert_deliveries (
    id           TEXT PRIMARY KEY,
    rule_id      TEXT NOT NULL,
    workspace_id TEXT NOT NULL,
    trigger_type TEXT NOT NULL,
    channel      TEXT NOT NULL,
    destination  TEXT NOT NULL,
    message      TEXT NOT NULL,
    status       TEXT NOT NULL,
    http_status  INT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS automation_workflows (
    id            TEXT PRIMARY KEY,
    workspace_id  TEXT NOT NULL,
    name          TEXT NOT NULL,
    trigger_event TEXT NOT NULL,
    active        BOOLEAN NOT NULL DEFAULT TRUE,
    steps_json    JSONB NOT NULL DEFAULT '[]'::jsonb,
    run_count     INT NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS automation_runs (
    id              TEXT PRIMARY KEY,
    workflow_id     TEXT NOT NULL,
    workspace_id    TEXT NOT NULL,
    trigger_event   TEXT NOT NULL,
    recipient       TEXT NOT NULL,
    properties_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    steps_json      JSONB NOT NULL DEFAULT '[]'::jsonb,
    started_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS automation_delayed_jobs (
    id           TEXT PRIMARY KEY,
    run_id       TEXT NOT NULL,
    workflow_id  TEXT NOT NULL,
    workspace_id TEXT NOT NULL,
    step_order   INT NOT NULL,
    from_address TEXT NOT NULL,
    recipient    TEXT NOT NULL,
    subject      TEXT NOT NULL,
    html_body    TEXT NOT NULL DEFAULT '',
    text_body    TEXT NOT NULL DEFAULT '',
    scheduled_at TIMESTAMPTZ NOT NULL,
    status       TEXT NOT NULL DEFAULT 'scheduled'
                 CHECK (status IN ('scheduled', 'dispatching', 'executed', 'blocked', 'failed', 'skipped')),
    message_id   TEXT,
    detail       TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_automation_jobs_due ON automation_delayed_jobs (status, scheduled_at) WHERE status = 'scheduled';
