# PentAGI parity: closing the gaps

This tracks the capabilities PentAGI had that ARTEX lacked, and how each is now
addressed. ARTEX keeps its own advantages (evidence-bound findings, per-action
governance, per-task isolation); these changes only close the distance.

| Gap (PentAGI had it) | Status in ARTEX | How to enable |
|---|---|---|
| Granular LLM/decision observability (Langfuse/Grafana) | Spans already emitted; now with a one-command local UI and Langfuse wiring | `docker-compose.observability.yml` — see [observability-langfuse.md](observability-langfuse.md) |
| Persistent vector memory (pgvector) | Store + isolation + retention done; `vecmem` package with **both write and read paths wired** (embed on write, recall at planning) | `docker-compose.pgvector.yml` + `db/optional/vector_memory.sql` — see [vector-memory.md](vector-memory.md) |
| Broad multi-LLM / air-gapped | Any OpenAI-compatible endpoint + Ollama already supported; added gateway presets and an air-gapped overlay | `docker-compose.airgap.yml` + expanded LLM catalog — see [local-models.md](local-models.md) |

## Notes

- **Observability** and **multi-LLM** are config-complete and verifiable by
  reading the files. The multi-LLM breadth was already architectural (the
  `compatible` LLM format speaks to every OpenAI-compatible provider); the change
  adds one-click presets and a no-egress local path.
- **Vector memory**'s database side is complete and isolated behind an opt-in
  overlay and hand-applied schema, so a default install is unchanged. Both Go
  pieces (embedding on write, recall at planning) are now wired — see
  [vector-memory.md](vector-memory.md); a build is still needed to compile them.
- None of these overlays change the base `docker-compose.yml`; leave an overlay
  out and that capability is simply absent.

## Air-gapped image mirror

Every overlay pins its image by digest (`image@sha256:…`), so a pull is
reproducible and tamper-evident. For a *fully* air-gapped install the images must
also live inside the isolated network, in your own registry — the `internal: true`
network in `docker-compose.airgap.yml` has no route to Docker Hub by design.

Mirror the pinned digests once, from a staging host that does have egress, into
`registry.internal` (your private registry):

```bash
# Pin list — copy the exact image@sha256 refs from the overlays, do not re-resolve tags.
imgs=(
  "ollama/ollama:0.5.7@sha256:7e672211886f8bd4448a98ed577e26c816b9e8b052112860564afaa2c105800e"
  "jaegertracing/all-in-one:1.62.0@sha256:836e9b69c88afbedf7683ea7162e179de63b1f981662e83f5ebb68badadc710f"
  "pgvector/pgvector:pg16@sha256:e6d8e5e37ceb25639628e11ca011b90ff6f2b7beb9c2698b2575f3b0038a4c30"
)
for ref in "${imgs[@]}"; do
  docker pull "$ref"                                   # verifies the digest on pull
  name="registry.internal/${ref#*/}"                   # keep repo path, drop the hub host
  docker tag  "$ref" "${name%@*}"
  docker push "${name%@*}"
done
```

Then point the overlays at the mirror with a one-line env override per service
(`ARTEX_OLLAMA_IMAGE`, etc.) or a small `docker-compose.mirror.yml` that only
rewrites the three `image:` fields to `registry.internal/…@sha256:…` — keep the
**same digests**, so the mirror is provably the bytes you reviewed. Nothing here
touches the base compose file; omit the mirror overlay and the public digests are
used as before.

## Not ported (by design)

The Cairn-style roleless blackboard stays out of this repo: it is an exploratory
spike for a separate sandbox, conditioned on the governance layer, and carries a
documented abuse history. Its design and preconditions are in
[cairn-spike.md](cairn-spike.md); only the shared governance primitives it reuses
(`risk_level`, intercept, telemetry) live here, never the blackboard engine.
