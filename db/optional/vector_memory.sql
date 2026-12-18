-- OPT-IN vector memory schema (roadmap item 2). NOT part of ARTEX's automatic,
-- checksum-locked migrations: apply it by hand, once, against a database running
-- the pgvector image (docker-compose.pgvector.yml). It is safe to re-run.
--
--   docker compose -f docker-compose.yml -f docker-compose.pgvector.yml \
--     exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
--     < db/optional/vector_memory.sql
--
-- It adds cross-engagement semantic memory: "which approaches worked before"
-- for a technique or finding, retrievable by embedding similarity. Every row is
-- scoped to a tenant so one client's memory never surfaces for another.

CREATE EXTENSION IF NOT EXISTS vector;

-- One memory item: a short natural-language note (what was tried and the
-- outcome) plus its embedding. kind separates reusable playbook knowledge from
-- engagement-specific recall. embedding dimension 1536 matches text-embedding-3
-- / most OpenAI-compatible embedding models; change it to match your model and
-- reapply before storing anything.
CREATE TABLE IF NOT EXISTS engagement_memory (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id   TEXT        NOT NULL,
    task_id     TEXT,                              -- NULL for cross-engagement playbook notes
    kind        TEXT        NOT NULL DEFAULT 'approach'
                            CHECK (kind IN ('approach', 'technique', 'finding', 'note')),
    technique   TEXT,                              -- e.g. ATT&CK id, 'kerberoasting'
    content     TEXT        NOT NULL,
    outcome     TEXT        NOT NULL DEFAULT 'unknown'
                            CHECK (outcome IN ('worked', 'failed', 'partial', 'unknown')),
    embedding   vector(1536) NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Retention: a background job deletes rows past this time. NULL = keep.
    expires_at  TIMESTAMPTZ
);

-- Tenant isolation must be cheap on every read.
CREATE INDEX IF NOT EXISTS engagement_memory_tenant_idx
    ON engagement_memory (tenant_id, kind);

CREATE INDEX IF NOT EXISTS engagement_memory_expiry_idx
    ON engagement_memory (expires_at)
    WHERE expires_at IS NOT NULL;

-- Approximate nearest-neighbour search by cosine distance. ivfflat needs ANALYZE
-- after a meaningful amount of data is loaded; lists=100 suits up to ~100k rows.
CREATE INDEX IF NOT EXISTS engagement_memory_embedding_idx
    ON engagement_memory
    USING ivfflat (embedding vector_cosine_ops)
    WITH (lists = 100);

-- Retrieval is always tenant-scoped, e.g.:
--   SELECT content, outcome, technique
--     FROM engagement_memory
--    WHERE tenant_id = $1
--      AND (expires_at IS NULL OR expires_at > now())
--    ORDER BY embedding <=> $2        -- $2 = query embedding
--    LIMIT 5;
