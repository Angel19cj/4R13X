# Cairn-style roleless blackboard — spike design (roadmap item 9)

**Status: design only. This spike is deliberately NOT implemented in this repository.**

ARTEX's planner/worker model has fixed roles and a dual-graph memory. Cairn's pattern is the
opposite: no fixed roles, agents reading and writing a shared "blackboard" and self-organizing
around it. It is worth *evaluating* — but it carries a documented abuse history and removes the
role boundaries ARTEX relies on for governance. So it stays an isolated experiment, outside the
main tree, and only under conditions below.

## Why it is kept out of the repo

- A roleless blackboard means any agent can act on anything another wrote. Without ARTEX's
  per-role tool scoping, that is a much larger blast radius.
- The pattern has been abused; shipping it inside the governed product would be an implicit
  endorsement. A spike must prove the governance holds *before* any of it comes near ARTEX.

## Preconditions (all required before writing any spike code)

1. **Separate sandbox, separate repo.** Not a branch of ARTEX; its own throwaway environment
   with no path to production data, credentials, or live targets.
2. **Governance from day one, not retrofitted.** The per-tool `risk_level` gate (roadmap item 7,
   now in `MCPProfile.RiskFor`) is wired into the blackboard's action dispatch *first* — every
   blackboard action resolves to allow/ask/deny, default **ask**, before the first agent runs.
3. **Scope + approval layer intact.** The same intercept/guard allow/ask/deny semantics apply to
   blackboard writes that trigger actions; no action bypasses human approval.
4. **Observability on.** The `artex.planner.decision`-style spans (now in `telemetry/`) extended
   to blackboard reads/writes, so every self-organized step is traceable.

## What the spike must answer (exit criteria)

- Does the per-action governance actually contain a roleless swarm, or do emergent interactions
  defeat it? (If it cannot be contained, the spike ends there — that is a valid, useful result.)
- Does the blackboard produce better exploration than the planner/worker split on a fixed
  benchmark, enough to justify the larger blast radius?
- Can every action be attributed and approved the way a single-role worker's can?

## Relationship to the main tree

Nothing from the spike merges into ARTEX until it clears the exit criteria **and** a security
review of the governance containment. The in-repo footprint is this document and the shared
governance primitives it reuses (`risk_level`, intercept, telemetry) — never the blackboard
engine itself.
