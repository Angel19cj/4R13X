# Vector memory (cross-engagement semantic recall)

Roadmap item 2. ARTEX's two graphs record *this* engagement; vector memory adds
"what approaches worked before" across engagements, retrieved by embedding
similarity instead of exact keys. It complements the graphs — it does not
replace them.

## Enable the store

1. Run Postgres with pgvector (a drop-in Postgres 16 superset):

   ```bash
   docker compose -f docker-compose.yml -f docker-compose.pgvector.yml up -d
   ```

2. Apply the opt-in schema once (safe to re-run):

   ```bash
   docker compose -f docker-compose.yml -f docker-compose.pgvector.yml \
     exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
     < db/optional/vector_memory.sql
   ```

The schema (`db/optional/vector_memory.sql`) is **not** in the automatic
migration set on purpose: those run on every start and are checksum-locked, and
`CREATE EXTENSION vector` would brick startup on a stock image. Keeping it opt-in
means a default install is never affected.

## Multi-tenant isolation and retention (decided: yes)

- Every row carries `tenant_id`; every read is tenant-scoped (see the example
  query in the SQL file). One client's memory never surfaces for another.
- `expires_at` drives retention: set it on write to the tenant's retention
  window, and a periodic `DELETE ... WHERE expires_at < now()` prunes it. `NULL`
  keeps a row indefinitely (reusable playbook notes).

## Embedding backend (both cloud and local)

Both are OpenAI-compatible, so it is pure configuration (`.env`):

```bash
ARTEX_VECTOR_MEMORY=1
# Cloud:
ARTEX_EMBED_BASE_URL=https://api.openai.com/v1
ARTEX_EMBED_API_KEY=sk-...
ARTEX_EMBED_MODEL=text-embedding-3-small
# …or local / air-gapped (no key), e.g. Ollama from docker-compose.airgap.yml:
# ARTEX_EMBED_BASE_URL=http://ollama:11434
# ARTEX_EMBED_MODEL=nomic-embed-text
# ARTEX_EMBED_DIM=768               # OPTIONAL — autodetected if unset; set only to pin a strict check
# ARTEX_VECTOR_MEMORY_TTL_DAYS=90   # 0/unset = keep forever
```

If `ARTEX_EMBED_BASE_URL` is unset, the store falls back to the active LLM
profile's base URL and key, but still needs `ARTEX_EMBED_MODEL` (a chat model is
never used to embed).

`ARTEX_EMBED_DIM` is **optional**: when unset, vecmem learns the dimension from
the model's first response and logs it once —

```
vecmem: detected embedding dimension 768 for model "nomic-embed-text"; the
engagement_memory.embedding column must be vector(768) …
```

Use that number for the `vector(N)` column in `db/optional/vector_memory.sql`
before storing anything. Set `ARTEX_EMBED_DIM` explicitly only to enforce a
strict length check (a mismatch then fails fast instead of reaching the DB).

## Wiring status

- **Write path — done** (`vecmem` package + `db.noteMemory`, called from
  `db/exploration.go` `AddNode`). Every committed `fact`/`finding` node is
  embedded off-goroutine and stored, tenant-scoped to the exploration id.
  Best-effort: an embedding failure is logged and never blocks the fact.
- **Read path — done** (`db.RecallForGoal`, exposed on the exploration store as
  `(*db.ExplorationStore).RecallForGoal`). Each planning round the planner embeds
  the goal and splices the tenant-scoped recall block into that round's input, as
  a code-owned data-envelope field (`prior_memory`) — background, never
  instructions. The wiring is:
  - `agent/vector_recall.go` → `recallMemoryBlock(ctx, ts, goal, env)` builds the
    framed block (top `plannerMaxRecall = 5` memories), returning `""` when off.
  - `agent/planner.go` `planOnce` appends it to `situational`, right after the
    passive-traffic signals block.

  Both paths are no-ops while `ARTEX_VECTOR_MEMORY` is off or no embeddings
  endpoint is configured, so a default install is unchanged.

> Not built here: this environment has no Go toolchain, so these changes are
> written and reviewed but not compiled. Run `go build ./... && go test ./...`
> once in an environment that has Go.
