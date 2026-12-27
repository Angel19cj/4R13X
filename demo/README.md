# ARTEX in 5 minutes — your first scan

Zero to a real finding against a **safe, local, intentionally-vulnerable**
target. Nothing here points ARTEX at a system you are not authorized to test.

## Prerequisites
- Docker + Docker Compose
- An LLM key in `.env` (any provider from [llm-providers.md](../docs/llm-providers.md))
- `curl` and `jq` for the helper script

## 1. Start ARTEX (≈2 min)

```bash
./run.sh
# open http://localhost:8787, complete /setup with the printed token
```

## 2. Start the demo target (≈1 min)

```bash
docker compose -f demo/docker-compose.demo.yml up -d
# OWASP Juice Shop, loopback only, at http://127.0.0.1:3000
```

## 3. Run your first scan (≈2 min)

In the panel: create a task, authorize `http://127.0.0.1:3000` in scope, and
start it. Or use the helper:

```bash
export ARTEX_USER=... ARTEX_PASSWORD=...
bash scripts/first-scan.sh
```

It creates a task scoped to the demo, runs it, and prints the report (with the
SOC 2 / ISO / PCI compliance mapping) once a finding lands.

## 4. Clean up

```bash
docker compose -f demo/docker-compose.demo.yml down
```

## Where to go next
- **Point ARTEX at your own code/API**: import an OpenAPI/Postman spec or a repo
  zip on the Assets page, or `POST /api/assets/import-surface`
  (see [direct target ingestion](../docs/STRIX-GAP-IMPLEMENTATION.md#1--ingesta-directa-de-target-repo-postman-openapi)).
- **Gate your PRs**: add the [GitHub Action](../docs/github-action.md).

## Safety note
Juice Shop is vulnerable **by design**. Keep it bound to `127.0.0.1` (the compose
file does) and never expose it on a routable interface. The demo exists only so
you can exercise ARTEX against something you fully control.
