# Tool catalog: growing ARTEX's reach, 5 tools at a time (roadmap item 6)

HexStrike-style breadth — many security tools behind one agent — without giving up ARTEX's
governance. The pattern: **each tool is an MCP server**, registered by the operator with an
explicit **`risk_level`** (see [MCP-CONTAINERS.md](MCP-CONTAINERS.md)), added in small reviewed
batches rather than as one giant drop.

## Why MCP servers, not baked-in binaries

- Each tool is a separate, pinned container image, isolated like any other worker tool: per-task
  network, egress proxy, read-only rootfs, dropped capabilities.
- The agent cannot register or change a server; only the operator's `mcp-profiles.json` can.
- Every tool carries a `risk_level` (`allow` | `ask` | `deny`, default **`ask`**), so a newly
  added tool is never auto-allowed — it asks for approval until the operator classifies it.
- Tools are discovered per task; nothing is pulled on demand.

## The batch workflow

1. Pick **five** related tools (one phase: recon, or web fuzzing, or exploitation).
2. For each, build/pin an admin image that exposes it over stdio MCP (derive from the base MCP
   image; executables live in the image, no extra `VOLUME`s).
3. Register the five (runner `mcp-profiles.json` for execution + the management page so agents
   can see them), then set each one's `risk_level` in the DB (see
   [MCP-CONTAINERS.md](MCP-CONTAINERS.md) — classification lives in `mcp_servers.risk_level`,
   not the runner file):
   - **`allow`** — read-only, non-mutating, low-noise (passive recon, fingerprinting).
   - **`ask`** — active scanning or anything that sends attack traffic (the default when unset).
   - **`deny`** — kept registered but off until a specific engagement turns it on.
4. Review the batch, enable it for the intended agents, run one task to confirm discovery, then
   move to the next five. Keep batches small so each risk classification is actually considered.

## Example first batch (web recon / fuzzing)

Runner execution profiles (`mcp-profiles.json`) — no risk here, that is DB state:

```json
{
  "httpx":  { "image": "artex-mcp-httpx:local",  "command": "/usr/local/bin/httpx-mcp",  "memory_mib": 512 },
  "katana": { "image": "artex-mcp-katana:local", "command": "/usr/local/bin/katana-mcp", "memory_mib": 1024 },
  "nuclei": { "image": "artex-mcp-nuclei:local", "command": "/usr/local/bin/nuclei-mcp", "memory_mib": 2048 },
  "ffuf":   { "image": "artex-mcp-ffuf:local",   "command": "/usr/local/bin/ffuf-mcp",   "memory_mib": 1024 },
  "sqlmap": { "image": "artex-mcp-sqlmap:local", "command": "/usr/local/bin/sqlmap-mcp", "memory_mib": 2048 }
}
```

Classification lives in the DB and is set from the MCP management page: the server
editor's **Risk level** field for the per-server default, and the **tools** tab for
per-tool overrides. The equivalent SQL (useful for scripting a batch):

```sql
UPDATE mcp_servers SET risk_level='allow' WHERE name IN ('httpx','katana');
UPDATE mcp_servers SET risk_level='ask'   WHERE name IN ('nuclei','ffuf','sqlmap');
-- optional per-tool override: a read-only nuclei sub-tool may run without asking
UPDATE mcp_tools_cache SET risk_level='allow'
 WHERE tool_name='nuclei_info_templates'
   AND server_id=(SELECT id FROM mcp_servers WHERE name='nuclei');
```

Rationale: `httpx`/`katana` are read-only recon → `allow`. `nuclei`/`ffuf` send active probes →
`ask`. `sqlmap` is injection-heavy → `ask` (set `deny` outside engagements that authorize
automated SQLi). Images are the operator's to build and pin; the names above are placeholders.

## Relationship to the baked-in AD tooling

The AD skills (`ad-kerberos`, `ad-postex`, `netexec`) ship **in the worker image**, not as MCP
servers, because they are tightly coupled (shared Kerberos/credential state, proxychains
routing) and already governed by their SKILL.md gates plus `intercept`/`guard`. The MCP catalog
is for **independent, swappable** tools where per-server `risk_level` (in the DB) is the right
unit of control. Both routes end at the same approval layer.
