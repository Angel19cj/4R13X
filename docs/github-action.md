# ARTEX as a PR gate (GitHub Action)

Run ARTEX inside CI, scoped to the files a pull request changed, and fail the
check when findings reach a severity threshold. Results are uploaded as **SARIF**
so GitHub shows them as inline annotations on the PR.

This is gap #2 from [STRIX-GAP-IMPLEMENTATION.md](./STRIX-GAP-IMPLEMENTATION.md):
the piece that lets a team put ARTEX in their pipeline the way Strix markets.

## What it does

1. Starts the published ARTEX server image as a container.
2. Packs the checkout into a zip and, when `diff-scope` is on, computes the list
   of files the PR changed (`git diff base...HEAD`).
3. Logs in, creates a task, and ingests the surface via
   `POST /api/assets/import-surface` — **diff-scoped** through `only_paths`, so a
   large repo only re-scans what the PR touched.
4. Runs the task to completion.
5. Fetches `GET /api/report?...&format=sarif` and `...&format=gate&fail_on=<sev>`.
6. Uploads the SARIF and **exits non-zero** when the gate verdict is `fail`.

The Action is a thin driver over the documented HTTP API
([`scripts/ci-scan.sh`](../scripts/ci-scan.sh)). ARTEX is not re-embedded and
does not fetch anything over the network on its own.

## Usage

```yaml
name: security
on: pull_request
permissions:
  contents: read
  security-events: write   # required to upload SARIF
jobs:
  artex:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0     # needed for the diff
      - uses: Angel19cj/ARTEX@v1
        with:
          username: ${{ secrets.ARTEX_USER }}
          password: ${{ secrets.ARTEX_PASSWORD }}
          fail-on: high
          diff-scope: "true"
```

## Inputs

| Input | Default | Meaning |
|---|---|---|
| `image` | `ghcr.io/angel19cj/artex:latest` | ARTEX server image to run. |
| `username` / `password` | — | Operator credentials. **Pass repo secrets**, never inline. |
| `goal` | read-only surface review | Task goal. |
| `fail-on` | `high` | `critical` \| `high` \| `medium` \| `low`. A finding at or above this fails the check. |
| `diff-scope` | `true` | Scan only the PR's changed files. |
| `base-ref` | PR base, else `HEAD~1` | Base of the diff. |
| `sarif-file` | `artex.sarif` | Where the SARIF is written. |
| `timeout-seconds` | `1800` | Max wait for the scan. |

## Governance in CI

A CI run has no human to approve an intrusive action, so the HITL gate is
replaced by the server's standing guardrails, **not** removed:

- **Scope + deny-list + budgets** are the guardrails. Keep intrusive actions
  denied in the server config unless the workflow explicitly opts in.
- The task runs in **Turbo** so it does not block on an approval no one can give;
  Turbo auto-accepts *approval prompts* only — it does **not** widen scope, lift
  deny rules, or change sandbox egress.
- The privacy gateway and egress governor still apply to the agent's traffic.
- Credentials come from **repo secrets** (`ARTEX_USER`, `ARTEX_PASSWORD`) and the
  runner token from a secret — never from the workflow YAML or logs.

## Severity → SARIF level

| ARTEX severity | SARIF level | Fails `fail-on: high`? |
|---|---|---|
| Critical | `error` | yes |
| High | `error` | yes |
| Medium | `warning` | no |
| Low / other | `note` | no |

The gate and the SARIF both use the report's confirmed-findings view: a finding
triaged as false-positive, duplicate or ignored is excluded from each.
