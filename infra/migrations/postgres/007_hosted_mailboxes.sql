-- 007_hosted_mailboxes.sql
-- Hosted Custom-Domain Mailboxes, Aliases, Threaded Messages & Native Linux Maildir Metadata

CREATE TABLE IF NOT EXISTS mailboxes (
    id                 TEXT PRIMARY KEY,
    workspace_id       TEXT NOT NULL,
    address            TEXT NOT NULL UNIQUE,
    local_part         TEXT NOT NULL,
    domain             TEXT NOT NULL,
    display_name       TEXT NOT NULL,
    status             TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    quota_mb           BIGINT NOT NULL DEFAULT 5120,
    used_bytes         BIGINT NOT NULL DEFAULT 0,
    is_catch_all       BOOLEAN NOT NULL DEFAULT FALSE,
    auto_reply_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    auto_reply_subject TEXT NOT NULL DEFAULT '',
    auto_reply_body    TEXT NOT NULL DEFAULT '',
    signature_html     TEXT NOT NULL DEFAULT '',
    imap_username      TEXT NOT NULL UNIQUE,
    app_password_hash  TEXT NOT NULL,
    app_password_salt  TEXT NOT NULL,
    maildir_path       TEXT NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mailboxes_workspace ON mailboxes (workspace_id);
CREATE INDEX IF NOT EXISTS idx_mailboxes_domain ON mailboxes (domain);

CREATE TABLE IF NOT EXISTS mailbox_aliases (
    id                TEXT PRIMARY KEY,
    workspace_id      TEXT NOT NULL,
    source_address    TEXT NOT NULL UNIQUE,
    target_mailbox_id TEXT NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    target_address    TEXT NOT NULL,
    enabled           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mailbox_aliases_workspace ON mailbox_aliases (workspace_id);

CREATE TABLE IF NOT EXISTS mailbox_messages (
    id                TEXT PRIMARY KEY,
    workspace_id      TEXT NOT NULL,
    mailbox_id        TEXT NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    thread_id         TEXT NOT NULL,
    message_id_header TEXT NOT NULL DEFAULT '',
    in_reply_to       TEXT NOT NULL DEFAULT '',
    direction         TEXT NOT NULL CHECK (direction IN ('inbound', 'outbound')),
    folder            TEXT NOT NULL CHECK (folder IN ('inbox', 'sent', 'drafts', 'spam', 'archive', 'trash')),
    from_address      TEXT NOT NULL,
    to_addresses      JSONB NOT NULL DEFAULT '[]'::jsonb,
    cc_addresses      JSONB NOT NULL DEFAULT '[]'::jsonb,
    bcc_addresses     JSONB NOT NULL DEFAULT '[]'::jsonb,
    subject           TEXT NOT NULL DEFAULT '',
    snippet           TEXT NOT NULL DEFAULT '',
    text_body         TEXT NOT NULL DEFAULT '',
    html_body         TEXT NOT NULL DEFAULT '',
    attachments       JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_read           BOOLEAN NOT NULL DEFAULT FALSE,
    is_starred        BOOLEAN NOT NULL DEFAULT FALSE,
    labels            JSONB NOT NULL DEFAULT '[]'::jsonb,
    size_bytes        BIGINT NOT NULL DEFAULT 0,
    guard_verdict     TEXT NOT NULL DEFAULT 'pass',
    spam_score        DOUBLE PRECISION NOT NULL DEFAULT 0,
    ai_phish_score    DOUBLE PRECISION NOT NULL DEFAULT 0,
    received_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mailbox_messages_mailbox_folder ON mailbox_messages (mailbox_id, folder, received_at DESC);
CREATE INDEX IF NOT EXISTS idx_mailbox_messages_thread ON mailbox_messages (mailbox_id, thread_id, received_at ASC);
CREATE INDEX IF NOT EXISTS idx_mailbox_messages_workspace ON mailbox_messages (workspace_id);
