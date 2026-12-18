-- Send-It Migration 006: Durable Bounded-Context State Snapshots & Tenant RLS Helpers

CREATE TABLE IF NOT EXISTS platform_state_snapshots (
    namespace   TEXT PRIMARY KEY,
    payload     JSONB NOT NULL DEFAULT '{}'::jsonb,
    version     BIGINT NOT NULL DEFAULT 1,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_platform_state_updated ON platform_state_snapshots (updated_at DESC);

-- Tenant Row-Level Security (RLS) helper function for session-scoped workspace isolation
CREATE OR REPLACE FUNCTION sendit_current_workspace_id() RETURNS TEXT AS $$
BEGIN
    RETURN NULLIF(current_setting('app.workspace_id', TRUE), '');
END;
$$ LANGUAGE plpgsql STABLE;
