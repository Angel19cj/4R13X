-- Plan #8: global target memory. A first-class, cross-task store of durable
-- facts learned about a host (tech stack, WAF presence, open ports, observed
-- rate limit, ...), so a later task — or a sibling worker — can read what is
-- already known about a target instead of re-probing it from scratch.
--
-- This is deliberately GLOBAL, not task-scoped: it is keyed by host and is not
-- part of any task archive. There is no FK to tasks on source_task_id so an
-- entry outlives the task that learned it (the task may be archived/deleted).
--
-- Each entry carries an optional TTL via expires_at: NULL means it never
-- expires; a non-NULL value means readers must treat it as stale once passed
-- (queries filter it out and PurgeExpiredTargetMemory reclaims the row). One
-- entry per (host, mkey) — a new observation upserts the latest value.
CREATE TABLE IF NOT EXISTS target_memory (
    id             BIGSERIAL PRIMARY KEY,
    host           TEXT NOT NULL CHECK (length(btrim(host)) > 0),
    mkey           TEXT NOT NULL CHECK (length(btrim(mkey)) > 0),
    value          JSONB NOT NULL,
    source_task_id BIGINT,
    confidence     REAL NOT NULL DEFAULT 1.0 CHECK (confidence >= 0 AND confidence <= 1),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at     TIMESTAMPTZ,
    CONSTRAINT target_memory_host_key UNIQUE (host, mkey)
);
CREATE INDEX IF NOT EXISTS target_memory_host_idx ON target_memory (host);
CREATE INDEX IF NOT EXISTS target_memory_expiry_idx ON target_memory (expires_at) WHERE expires_at IS NOT NULL;
DROP TRIGGER IF EXISTS trg_target_memory_upd ON target_memory;
CREATE TRIGGER trg_target_memory_upd BEFORE UPDATE ON target_memory
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
