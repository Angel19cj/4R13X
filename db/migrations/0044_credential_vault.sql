-- Plan #10: global credential vault. A cross-task store of credentials and
-- secrets usable against a host, so a credential recovered in one task can be
-- reused in a later task against the same host instead of being re-discovered.
--
-- It is GLOBAL, not task-scoped (unlike task_credentials, which stays the
-- per-task list of user-declared/self-registered accounts): keyed by host, with
-- no FK to tasks so an entry outlives the task that found it. source_task_id is
-- advisory provenance only.
--
-- The secret column is sealed at rest by db/secrets.go (AAD "credential_vault.
-- secret"), registered as colVaultSecret; the sealing/backfill/rotation
-- machinery covers it automatically. kind distinguishes a cleartext password
-- from a hash (pass-the-hash), a token, or a key.
CREATE TABLE IF NOT EXISTS credential_vault (
    id             BIGSERIAL PRIMARY KEY,
    host           TEXT NOT NULL CHECK (length(btrim(host)) > 0),
    username       TEXT NOT NULL,
    secret         TEXT NOT NULL DEFAULT '',
    kind           TEXT NOT NULL DEFAULT 'password' CHECK (kind IN ('password','hash','token','key')),
    source_task_id BIGINT,
    note           TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT credential_vault_host_user_kind UNIQUE (host, username, kind)
);
CREATE INDEX IF NOT EXISTS credential_vault_host_idx ON credential_vault (host);
DROP TRIGGER IF EXISTS trg_credential_vault_upd ON credential_vault;
CREATE TRIGGER trg_credential_vault_upd BEFORE UPDATE ON credential_vault
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
