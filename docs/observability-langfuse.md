# LLM observability: traces, Jaeger and Langfuse

ARTEX already instruments every LLM call with OpenTelemetry GenAI spans (package
`telemetry`, plus `llmrec/otel.go`). The spans carry the operation, provider,
request model, conversation/task id, finish reasons and token usage — enough to
answer *why* the agent did what it did, not just what it found. Export is
**opt-in**: nothing is created or sent until an OTLP endpoint is configured.

This closes roadmap item 1 (granular decision observability). Two backends:

## Option A — local trace UI (Jaeger), zero accounts

```bash
docker compose -f docker-compose.yml -f docker-compose.observability.yml up -d
```

Open <http://localhost:16686>, service **artex**. Each task's LLM calls appear as
spans with their model, token counts and finish reason. Jaeger runs on an
internal network and cannot egress.

## Option B — Langfuse (prompt-level LLM tracing + evals)

Langfuse ingests OTLP directly, so no sidecar is needed — point ARTEX at its
OTLP endpoint. In `.env`:

```bash
OTEL_EXPORTER_OTLP_ENDPOINT=https://cloud.langfuse.com/api/public/otel
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Basic <base64(public_key:secret_key)>
OTEL_SERVICE_NAME=artex
```

For self-hosted Langfuse, use its own Docker stack (it needs ClickHouse, Redis
and object storage of its own) and set the endpoint to your instance's
`/api/public/otel`. Do **not** add the observability overlay in that case.

## Capturing content

By default spans carry metadata, never prompts. To include the model's
reasoning/output (prompts are still never captured):

```bash
OTEL_INSTRUMENTATION_GENAI_CAPTURE_CONTENT=SPAN_ONLY
ARTEX_OTEL_CAPTURE_REASONING=true
```

## What is still code, not config

The spans today cover LLM calls. A richer **planner-decision span**
(`artex.planner.decision` — which intent was chosen, over which alternatives,
linked to the exploration-graph node) is a small addition in the planner
(`agent/`) on top of the existing `telemetry` helpers, and is the natural next
step once this pipeline is in use.
