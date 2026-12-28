# Autonomy & quality plan — implementation status

Status of the plan to close the gaps vs sapper-v2 / Cairn / OpenHack
(see [COMPETITIVE-GAPS-SAPPER-CAIRN-OPENHACK.md](./COMPETITIVE-GAPS-SAPPER-CAIRN-OPENHACK.md)).
Branch: `feat/autonomy-quality`.

Honesty rule: an item is **Done** only when its code builds and its unit tests
pass (verified in Docker `golang:1.26.12-bookworm`). Items needing a live LLM +
PostgreSQL + running worker to verify end-to-end are marked **Core done (wiring
pending)** or **Designed** — not claimed as finished.

## Done (wired into the engine + tested)

Each is behind its own env switch and **off by default** — no behaviour change
until an operator opts in. All three fold into paths the engine already drives.

- **#2 Key-pool rotation** — `ARTEX_LLM_KEY_POOL`. `agent/keyrotate.go`
  (`keyRotatingProvider`) wraps a single-key provider with a `KeyPool`; a
  key-specific error (401/402/429/quota, via `llmpolicy.ShouldRotateKey`) rotates
  to the next key, rebuilds the provider through `Config.newSingleProvider` and
  retries (one try per key). Never rotates on 400/5xx/refusal. `Config.APIKeyPool`
  (comparable string) + `FromEnv`; `NewProvider` wraps only when >1 key.
  `keypool.go` moved `llmpool → llmpolicy` (leaf) to avoid an import cycle.
- **#4 Per-role model tiering** — `ARTEX_LLM_ROLE_TIERING`. `agent/tiering.go`
  `SelectProfileForRole`; wired in `server/task_llm.go` `currentFor`: with a
  multi-profile chain and no pin or explicit per-role binding, a strong role
  (planner) takes the costliest ready profile, a volume role (worker) the
  cheapest. Explicit bindings still win; a single-profile chain is untouched.
- **#8 Dollar spend cap** — `ARTEX_LLM_DOLLAR_CAP`, priced at
  `ARTEX_LLM_COST_MODEL` (else `ARTEX_LLM_MODEL`). `agent/budget.go`
  `BudgetLedger` prices its folded token total; on reaching the cap it folds into
  the existing `HardExhausted`/`Plan`/`Dispatch` gates, so the planner provider
  stops before the next request. Unpriced model → inert (token/turn/time budgets
  still apply). A positive cap creates a ledger even with no token budget. Wired
  at the single ledger-creation site (`server/engine_budget.go`).
- **#6 Native SAST — file walk** — `ingest/sourcefiles.go` (`ScanCodeFilesFS`),
  confined + bounded, honors ignores. Plus the **`source-scan` skill** with the
  challenge-and-validate loop (also covers #5 as methodology).

Deterministic tests (stub provider / synthetic usage, no live stack) cover each:
rotation reaching a working key / no-rotate on 400 / exhausting all keys /
pre-content stream rotation; tiering selection + no-op cases; the $-cap
trip+gates / unpriced inertness; and all three env parsers.

## Already present in ARTEX (no work needed)

- **#9 Hints (async human channel)** — already implemented: `POST /api/chat`
  ("hint …") adds a `KindHint` node (origin `human`) that the planner/worker read
  on the next round (`agent/tools.go` `ListByKind(db.KindHint, …)`). Cairn's
  "Hints" primitive already exists here.

## Live end-to-end check (whole stack, real model)

The full stack was brought up (panel + PostgreSQL + runner) and configured with
**DeepSeek V4 Flash via OpenRouter**. Verified: `POST /api/llm/test` round-trips
to DeepSeek (`ok`, reply "OK"); a real task decomposed its goal, issued a seed
intent and ran a worker, consuming **24 DeepSeek calls / ~407k tokens** recorded
in the per-model ledger. This exercises the engine → provider path the three
cores above hook into. (The three switches default off, so this run used none of
them; they are verified by the deterministic tests, which do not need the stack.)

## Designed, not yet implemented (deep runtime work)

Each needs the task engine / worker lifecycle and a running stack to build safely;
sketched here so the next pass is mechanical, not exploratory.

- **#1 Long-run watchdog**: a supervisor that detects a crashed/stalled task and
  resumes it (resume = existing `control` `resume`) with backoff; wrap-up at the
  budget/deadline. Lives beside the manager loop; reuse the endgame wrap-up path.
- **#3 Context-saturation recycling + handover**: when a worker nears its context
  window, have it write a structured handover node (facts + next intents) and let
  a fresh worker resume from it. Reuse the exploration graph + the existing
  compaction-window math (`ContextWindowK`).
- **#5 Independent validation (runtime)**: after a finding is confirmed, spawn a
  separate worker/sandbox that re-runs the PoC from the attached evidence and
  records a pass/fail before the report marks it verified. The `source-scan` skill
  already encodes the methodology; this is the engine-level automation.
- **#10 Attribution header**: opt-in per task, inject `X-ARTEX-Engagement:
  <task-id>` on the outbound request at the MITM re-request point in
  `traffic/capture.go` (NOT the CONNECT hop). Off by default — it changes
  target-visible traffic and conflicts with the stealth profile, so it must be an
  explicit per-engagement choice.
- **#11 Resume with inherited triage**: carry a prior run's finding triage into a
  new run against the same target (extend `source_task_ids` inheritance to copy
  triage state for matching findings).
- **#12 Dispatcher single-writer**: route all exploration-graph writes through one
  owner to tighten consistency (Cairn's pattern); a refactor of `ExplorationStore`
  write paths — do behind tests against a real PostgreSQL.
- **#13 Standalone binary + 1-line installer**: a `goreleaser`/CI target that
  ships the CLI face as a signed single binary with checksums; note ARTEX's
  server still needs PostgreSQL, so this is for the CLI/driver, not the full stack.

## Verification note

All **Done** items: `go build ./...` + `go vet` + `go test` green in the pinned
Docker toolchain (host has no Go), plus the live DeepSeek run above. The
**designed** items remain deep runtime work (task-engine / worker lifecycle) and
are intentionally not claimed as working end-to-end.
