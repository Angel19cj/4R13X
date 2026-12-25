# Integrations

ARTEX stays self-hosted. These integrations drive it over its own REST API or
read the telemetry it already exports — nothing here ships your data to a
third party you did not configure.

- [CI/CD: run an assessment in a pipeline](#cicd-run-an-assessment-in-a-pipeline)
- [Observability: Grafana and Splunk](#observability-grafana-and-splunk)

---

## CI/CD: run an assessment in a pipeline

You can drive ARTEX from any CI system by calling its REST API against an
instance you already run. The flow is:

1. `POST /api/auth/login` with `{username, password}` → `{ "token": "..." }`.
2. Send the token as `Authorization: Bearer <token>` on every other call.
3. `POST /api/tasks` with at least `{description, goal}` → `201` with the task
   (`id`, `status`). Scope it with `company_ids` and set `turbo:true` so the
   task's own approval prompts are auto-accepted in CI. `turbo` does **not**
   widen `target_gate`, block rules or sandbox egress — only authorized scope is
   ever reached.
4. Poll `GET /api/tasks/{id}` until `status` leaves the active set
   (`pending/queued/planning/running/paused`).
5. `GET /api/report?task={id}` returns the Markdown report
   (`text/markdown`). `GET /api/tasks/{id}/outcome` returns a machine-readable
   outcome if you prefer to gate on structured data.
6. Fail the build on your risk policy (e.g. any Critical/High finding).

A ready-to-adapt GitHub Actions workflow is at
[`docs/examples/github-actions-artex.yml`](examples/github-actions-artex.yml).
Copy it into `.github/workflows/`, set the `ARTEX_URL`, `ARTEX_USER`,
`ARTEX_PASS` secrets (and optionally the `ARTEX_COMPANY_ID` variable), and tune
the severity gate. The same `curl`/`jq` steps port directly to GitLab CI,
Jenkins or any runner.

**Authorization still applies in CI.** A pipeline run is a real assessment: only
point it at targets you are authorized to test, and prefer a scoped task
(`company_ids` / intercept rules) so `target_gate` stays on by default.

---

## Observability: Grafana and Splunk

ARTEX exports OpenTelemetry traces through the standard OTLP/HTTP exporter — one
GenAI span per LLM call, plus an `artex.planner.decision` span
(`gen_ai.operation.name = planner.decision`) for each planner decision, linked
to the exploration-graph node it acted on. Export is **off** until you set an
endpoint; see [`docs/OPS.md`](OPS.md) and the OTEL block in `.env.example`.

Point ARTEX at an OpenTelemetry Collector:

```bash
# .env
OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4318   # OTLP/HTTP, not gRPC 4317
# OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer <token>  # if your collector needs one
```

The Collector then fans the spans out to Grafana, Splunk, or both. ARTEX only
needs to know about the Collector; swapping backends is a Collector-config
change, not an ARTEX change.

### Grafana (Tempo)

```yaml
# otel-collector-config.yaml
receivers:
  otlp:
    protocols:
      http:            # ARTEX posts here on :4318
exporters:
  otlp/tempo:
    endpoint: tempo:4317            # Tempo's OTLP gRPC ingest
    tls:
      insecure: true
service:
  pipelines:
    traces:
      receivers: [otlp]
      exporters: [otlp/tempo]
```

Add Tempo as a data source in Grafana and explore the traces there. Filter on
`gen_ai.operation.name = planner.decision` to see the planner's decisions, or on
the GenAI spans to track per-call latency, model and token attributes. Derive
dashboards/alerts from span metrics (e.g. with the Collector's `spanmetrics`
connector feeding Prometheus).

### Splunk

Use the Collector's Splunk exporter — `splunk_hec` for Splunk Enterprise/Cloud
via HTTP Event Collector, or `sapm`/OTLP for Splunk Observability (APM):

```yaml
# otel-collector-config.yaml (Splunk HEC)
receivers:
  otlp:
    protocols:
      http:
exporters:
  splunk_hec:
    token: "${SPLUNK_HEC_TOKEN}"
    endpoint: "https://splunk.internal:8088/services/collector"
    source: "artex"
    sourcetype: "otel"
    index: "security"
service:
  pipelines:
    traces:
      receivers: [otlp]
      exporters: [splunk_hec]
```

Then search in Splunk (`index=security sourcetype=otel`) and build dashboards or
alerts on the span fields — for example, alert when a `planner.decision` span
carries an attribute marking a confirmed high-severity finding.

> Content capture is conservative by default: prompts are never exported; reply
> text only with `OTEL_INSTRUMENTATION_GENAI_CAPTURE_CONTENT=SPAN_ONLY`, and
> model reasoning only with `ARTEX_OTEL_CAPTURE_REASONING=true` as well. Keep
> these off unless your telemetry backend is in scope for that data.
