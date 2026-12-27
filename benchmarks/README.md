# ARTEX benchmark (reproducible)

Gap #7: credibility through a benchmark anyone can **re-run**, not a headline
number no one can check. The rule here is honesty: we publish the **method and
the raw output**, and we never report a score we have not verified by review.

See also [`../docs/XBOW_BENCHMARK.md`](../docs/XBOW_BENCHMARK.md) for the earlier
external-benchmark notes; this directory is the self-hosted, re-runnable suite.

## What it measures

Per target (a known, intentionally-vulnerable app run locally):

| Metric | Meaning |
|---|---|
| `findings_total` | Confirmed findings ARTEX reported (triaged-out excluded). |
| `valid_findings` | Of those, ones whose class matches the target's known ground truth (`expect` in `targets.yaml`) **and** survive reviewer check. |
| `false_positives` | Confirmed findings not corroborated on review. |
| `wall_clock_seconds` | Task start → finish. |
| `token_cost` | Prompt + completion tokens for the task. |
| `max_severity`, `counts` | From the report gate verdict. |

`valid_findings`, `false_positives` and `token_cost` are **null** in the raw
output until the reviewer step fills them — the runner does not self-grade.

## How to run

```bash
# 1. ARTEX up (../run.sh) with an LLM key in .env
# 2. then:
export ARTEX_URL=http://127.0.0.1:8787 ARTEX_USER=... ARTEX_PASSWORD=...
bash benchmarks/run.sh
```

The runner boots each target (loopback only), scopes a task to it, runs it,
and writes `results/<timestamp>/`:
- `results.json` — one row per target (metrics above),
- `<target>.sarif` — SARIF findings,
- `<target>.report.md` — full report with the compliance mapping.

Needs `docker`, `jq`, `yq`.

## Scoring (the reviewer step)

1. For each `<target>.report.md`, a reviewer confirms each finding against the
   evidence (PoC bound to traffic) and the target's known vulnerabilities.
2. Fill `valid_findings` / `false_positives` per row; read `token_cost` from the
   task's LLM usage in the panel.
3. Compute, across targets: detection rate (valid / known), false-positive rate
   (FP / total), median wall-clock, median token cost.

## Honesty rules (non-negotiable)

- **Never publish a number without the raw `results/` beside it.** Method + raw
  output or it did not happen.
- **No cherry-picking.** Report every target in `targets.yaml`, including the
  ones ARTEX did poorly on.
- **Pin images by digest** in CI so a result is reproducible over time (tags
  drift). The runner uses the tag for readability; CI overrides with a digest.
- A finding counts as valid only if it is **reproducible from the attached
  evidence** — the same bar as a real report, not model self-assertion.

## CI

A release job re-runs this suite against the pinned digests and publishes
`results/` as an artifact, so each version's numbers are reproducible and
diffable against the last.
