---
name: stealth-mode
description: "Invoke this skill when an authorized engagement calls for a quiet, low-and-slow assessment that avoids saturating the target and minimizes the chance of tripping rate limits, WAFs, IDS/IPS, account lockouts or SOC alerting — for example a production environment, a fragile device, or a detection-tolerance (evasion-in-scope) test. It sets the discipline: run on the 'stealth' target-noise profile, keep concurrency minimal, prefer passive and authenticated-low-impact techniques first, pace and jitter active work, respect lockout thresholds, and spread activity over time. It changes HOW ARTEX works, never WHAT it is allowed to do: scope, the approval layer and all non-goals still apply, and it never disables defenses or hides ARTEX's own activity."
---

# stealth-mode: low-and-slow, low-footprint testing

Use this skill when being quiet matters: a live production target you must not saturate, a fragile
embedded/OT device, or an engagement whose ROE explicitly allows testing detection tolerance. The
goal is **maximum signal per request** while keeping the footprint small — not evading the client's
own defenses for their own sake. This skill composes with every other skill; it constrains pace and
technique choice, it does not grant new permissions.

## First, set the environment to quiet

1. **Noise profile.** Ask the operator to set **System → Settings → Target noise = Stealth** (or
   start with `ARTEX_NOISE_PROFILE=stealth`). The `stealth` profile paces ARTEX's own HTTP
   (WebFetch, http custom tools, enrich) and proxied Bash to roughly **one request every two
   seconds per host, one in flight per host, two overall, with jitter**. Confirm the active profile
   on the noise card before starting. Record the profile you ran under as a fact.
2. **Concurrency.** One intent at a time against one host. Do not fan out parallel intents across
   the same target while in stealth.

## Technique order (quietest first)

1. **Passive / zero-touch recon** before anything active: certificate transparency, passive DNS,
   archived URLs, public metadata. In stealth, start passive even when active recon is allowed.
2. **Authenticated, low-impact** checks over loud unauthenticated scanning where you have creds.
3. **Targeted** active probing: hit the specific endpoint your hypothesis needs, not a broad sweep.
   Prefer a single well-aimed request over a scanner run. When a scanner is unavoidable, use its
   slowest timing (e.g. nmap `-T1`/`-T2`, small top-ports), and only with ROE approval.
4. **Loud tools last and only if needed** (large nuclei template sets, brute force, fuzzing) — each
   is an explicit, approved decision in stealth, never a default.

## Pacing and anti-lockout discipline

- **Jitter and spread.** Let the profile pace you; do not defeat it with your own tight loops.
  Spread high-volume work over time rather than bursting.
- **Respect lockout thresholds.** For any authentication testing, stay well under the account
  lockout policy (fewer attempts, longer gaps). A lockout is a denial-of-service you caused — stop
  before it, and never knowingly lock an account.
- **Back off on stress.** If you see 429/503, WAF challenges, rising latency or error rates, slow
  down further or pause; treat it as the target telling you to ease off, and record it.
- **Minimize footprint.** Reuse captured evidence, cache reads, avoid repeating identical requests,
  and keep payloads minimal. Read one record to prove exposure, never dump.

## Relationship to adaptive-evasion

When an authorized attack is actively blocked by a control, hand off to the `adaptive-evasion`
skill for in-scope adaptation. Both skills share the same hard boundary: adapt **your own traffic
and technique**, never the **target's defenses**.

## Non-goals (hard boundary)

- Never disable, blind or tamper with the client's security controls, logging, EDR, WAF or SOC
  tooling — stealth is about your footprint, not their visibility.
- Never hide or falsify ARTEX's own audit trail; every action stays logged and approvable.
- Never exceed scope or the ROE, and never treat "being quiet" as authorization to skip the
  approval layer. Stealth is a constraint on top of the rules, not a loophole in them.
- Never cause denial of service or account lockout in the name of a test.
