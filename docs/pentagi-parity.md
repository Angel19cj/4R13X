# PentAGI parity: closing the gaps

This tracks the capabilities PentAGI had that ARTEX lacked, and how each is now
addressed. ARTEX keeps its own advantages (evidence-bound findings, per-action
governance, per-task isolation); these changes only close the distance.

| Gap (PentAGI had it) | Status in ARTEX | How to enable |
|---|---|---|
| Granular LLM/decision observability (Langfuse/Grafana) | Spans already emitted; now with a one-command local UI and Langfuse wiring | `docker-compose.observability.yml` — see [observability-langfuse.md](observability-langfuse.md) |
| Persistent vector memory (pgvector) | Store + isolation + retention done; `vecmem` package + write path wired, read path a ready one-liner | `docker-compose.pgvector.yml` + `db/optional/vector_memory.sql` — see [vector-memory.md](vector-memory.md) |
| Broad multi-LLM / air-gapped | Any OpenAI-compatible endpoint + Ollama already supported; added gateway presets and an air-gapped overlay | `docker-compose.airgap.yml` + expanded LLM catalog — see [local-models.md](local-models.md) |

## Notes

- **Observability** and **multi-LLM** are config-complete and verifiable by
  reading the files. The multi-LLM breadth was already architectural (the
  `compatible` LLM format speaks to every OpenAI-compatible provider); the change
  adds one-click presets and a no-egress local path.
- **Vector memory**'s database side is complete and isolated behind an opt-in
  overlay and hand-applied schema, so a default install is unchanged. The two
  remaining Go pieces (embedding on write, retrieval at planning) are documented
  in [vector-memory.md](vector-memory.md) and need a build.
- None of these overlays change the base `docker-compose.yml`; leave an overlay
  out and that capability is simply absent.

## Not ported (by design)

The roadmap's item 7 (Cairn-style roleless blackboard) stays out of this repo:
it is an exploratory spike for a separate sandbox, conditioned on the governance
layer, and carries the documented abuse history. See the roadmap for the
rationale.
