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

## Done (runtime work, wired + tested)

The remaining plan items (all but #10) are now implemented, each as its own
commit on this branch with pure decision logic extracted and unit-tested. The
pure logic is covered by deterministic tests; the parts that only exercise under
a live stack (a real retest agent, a context-saturated worker, concurrent
workers on one graph) are wired at the established call sites and documented as
such — not independently claimed to have run end-to-end.

- **#1 Long-run watchdog** — `server/watchdog.go`. A supervisor loop beside the
  scheduler: `decideWatchdog` (pure, table-tested) classifies each live task from
  engine state — terminal/paused/queued/settling → leave; loops dead but not
  terminal → restart (`engine.Run`); idle past the stall window with no in-flight
  LLM call → nudge (`Task.Notify`). Per-task try cap with backoff; resets on
  progress. `ARTEX_WATCHDOG` (default on), `..._STALL_SECONDS/INTERVAL_SECONDS/MAX_TRIES`.
- **#3 Context-saturation handover** — `agent/handover.go`. When a worker run ends
  because the context window filled (`prompt_too_long` / `blocking_limit`, via the
  pure `isContextSaturationReason`), the worker writes a structured handover hint
  anchored to the intent (`buildHandoverText`: why it stopped + progress counts +
  resume/narrow guidance) so the planner re-dispatches with continuity instead of
  cold. On by default; `ARTEX_HANDOVER=off`.
- **#5 Independent validation** — `server/autovalidate.go`. On each scheduler tick,
  new findings past a dedicated watermark that meet the severity bar
  (`autoValidateQualifies`) start an independent retest through the existing
  machinery (`CreateFindingRetest` + `runConversation`): a fresh conversation +
  sandbox re-runs the PoC from the evidence and records a verdict. Off by default
  (`ARTEX_AUTO_VALIDATE`; `..._MIN_SEVERITY`, default high); fail-open if the
  retest agent isn't configured. New DB resolver `FindingIDForNode`.
- **#11 Resume with inherited triage** — `agent/finding_inherited_triage.go`. On
  `report_finding`, a fingerprint match against an **inherited** (source-task)
  finding that was dismissed (false_positive/ignored/duplicate) suppresses the
  re-report, citing the source task; `force_register` overrides.
  `selectInheritedDismissal` is pure and tested.
- **#12 Dispatcher single-writer** — `db/graph_writer.go`. All graph node writes
  already funnel through `ExplorationStore.AddNode`; when `ARTEX_GRAPH_SINGLE_WRITER=1`
  (default off), concurrent writes to the same exploration serialize through a
  per-exploration `keyedMutex` (tested under `-race`: same-key serializes,
  different keys don't block). Off = no-op, default path unchanged.
- **#13 Standalone binary + 1-line installer** — `scripts/get-artex.sh`. POSIX
  installer: detects os/arch, resolves the latest release tag, downloads the
  platform zip + `SHA256SUMS`, **verifies the checksum before unpacking**, installs
  to `~/.artex/<ver>` and symlinks `artex` onto the PATH. The release workflow
  already ships the signed 5-platform binaries + checksums + SBOM it consumes.

## Designed, not yet implemented (deliberately deferred)

- **#10 Attribution header** — intentionally **not** implemented (operator's
  instruction). Opt-in per task, would inject `X-ARTEX-Engagement: <task-id>` on
  the outbound request at the MITM re-request point in `traffic/capture.go` (NOT
  the CONNECT hop). Off by default — it changes target-visible traffic and
  conflicts with the stealth profile, so it must be an explicit per-engagement
  choice.

## Verification note

All items above: `go build ./...` + `go vet` green, and every new unit test green
in the pinned Docker toolchain (host has no Go), plus the live DeepSeek run above.
Pre-existing failures in `server/llm_runtime_url_guard_dial_test.go` (a nil-deref
in `guardModelConfig`, present at the branch base) and the `*AsRoot`
privilege/isolation self-tests (fail only because the Docker test runs as root)
are unrelated to this branch and untouched by it. The runtime items' live-stack
behaviour (retest agent, saturated worker, concurrent graph writers) is wired at
the established call sites but not independently claimed to have run end-to-end.
