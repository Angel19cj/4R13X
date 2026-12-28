# Autonomy & quality plan — implementation status

Status of the plan to close the gaps vs sapper-v2 / Cairn / OpenHack
(see [COMPETITIVE-GAPS-SAPPER-CAIRN-OPENHACK.md](./COMPETITIVE-GAPS-SAPPER-CAIRN-OPENHACK.md)).
Branch: `feat/autonomy-quality`.

Honesty rule: an item is **Done** only when its code builds and its unit tests
pass (verified in Docker `golang:1.26.12-bookworm`). Items needing a live LLM +
PostgreSQL + running worker to verify end-to-end are marked **Core done (wiring
pending)** or **Designed** — not claimed as finished.

## Done (built + tested as units)

- **#2 Key-pool rotation** — `llmpool/keypool.go`. Rotates across a profile's API
  keys on a key-specific error (429/401/402/quota) only. `ParseKeyPool` reads
  `ARTEX_LLM_KEY_POOL`. Complements the existing cross-profile failover.
- **#4 Per-role model tiering** — `agent/tiering.go`. `SelectModelForRole` sends
  strong roles (planner/commander) to the costliest configured model, volume
  roles to the cheapest; unpriced → keep operator order.
- **#8 Dollar spend cap** — `agent/pricing.go`. Versioned price table +
  `CostUSD` / `EstimateCostUSD` / `DollarCapExceeded`. Unpriced models never trip
  the dollar cap (token/turn/time budgets still apply).
- **#6 Native SAST — file walk** — `ingest/sourcefiles.go` (`ScanCodeFilesFS`),
  confined + bounded, honors ignores. Plus the **`source-scan` skill** with the
  challenge-and-validate loop (also covers #5 as methodology).

## Already present in ARTEX (no work needed)

- **#9 Hints (async human channel)** — already implemented: `POST /api/chat`
  ("hint …") adds a `KindHint` node (origin `human`) that the planner/worker read
  on the next round (`agent/tools.go` `ListByKind(db.KindHint, …)`). Cairn's
  "Hints" primitive already exists here.

## Core done, wiring pending (needs the running stack to verify end-to-end)

These are libraries ready to call; the remaining step touches the live engine/LLM
retry loop, which cannot be verified without a running stack + credentials.

- **#2 wiring**: call `KeyPool.RotateOn(err)` in the provider retry path and read
  `ARTEX_LLM_KEY_POOL` when building a profile's provider.
- **#4 wiring**: apply `SelectModelForRole` when choosing the profile for a
  planner vs a worker intent (the profile chain in `agent`/`llmpool`).
- **#8 wiring**: evaluate `DollarCapExceeded(model, spend.Tokens, capUSD)` beside
  the token/turn budget check in `agent/budget.go`, with `capUSD` a task field.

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

All **Done** items: `go build` + `go test` green in the pinned Docker toolchain
(host has no Go). The **wiring** and **designed** items are intentionally not
claimed as working end-to-end, because that requires a live LLM, PostgreSQL and a
running worker — which this environment cannot exercise. Next pass should wire the
three cores first (small, high-value) with tests against a running stack.
