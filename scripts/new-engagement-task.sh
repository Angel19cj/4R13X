#!/usr/bin/env bash
# new-engagement-task.sh — create an ARTEX task pre-wired for external CVE/advisory
# lookups.
#
# In ARTEX_SANDBOX=required mode a worker's egress only reaches hosts that are in
# the task's egress scope, so fetching an external CVE/advisory database (NVD,
# OSV, MITRE, GitHub advisories) is blocked unless you widen egress. The right
# way is a per-task *allow* rule (domain_suffix) — it opens the network to those
# hosts WITHOUT treating them as targets to attack. There is no global allow
# (global asset rules can only deny), so this must be set per task; passing the
# rules at creation means the per-task egress proxy starts with them already in
# its allowlist (adding them afterwards needs a pause+resume to re-provision).
#
# Usage:
#   ARTEX_TOKEN=<jwt> ./scripts/new-engagement-task.sh "<goal text>" [scope-ip-or-cidr ...]
#
# Env:
#   ARTEX_URL    panel base URL              (default http://127.0.0.1:8787)
#   ARTEX_TOKEN  Bearer JWT (required)       (POST /api/auth/login returns {"token":...})
#   ARTEX_LLM_PROFILE_ID  LLM profile id     (default 1)
#   CVE_DOMAINS  space-separated allow list  (default: the common CVE/advisory hosts)
#   TURBO        "true"/"false"              (default true)
#
# Examples:
#   ARTEX_TOKEN=$TOK ./scripts/new-engagement-task.sh \
#       "Assess https://app.example.com for common web vulnerabilities" example.com
#   # add an IP/CIDR target scope entry too:
#   ARTEX_TOKEN=$TOK ./scripts/new-engagement-task.sh "Assess 203.0.113.10" 203.0.113.10
#
# Note: the goal/scope you pass are the ACTUAL targets. The CVE domains are only
# opened for egress (enrichment); ARTEX still forbids reporting a finding from
# version/CVE matching alone.
set -euo pipefail

ARTEX_URL="${ARTEX_URL:-http://127.0.0.1:8787}"
PROFILE="${ARTEX_LLM_PROFILE_ID:-1}"
TURBO="${TURBO:-true}"
# Public CVE / advisory databases a worker may want to consult. domain_suffix,
# so subdomains (services.nvd.nist.gov, api.osv.dev, cveawg.mitre.org, …) match.
CVE_DOMAINS="${CVE_DOMAINS:-nist.gov osv.dev mitre.org github.com cve.org first.org cisa.gov}"

if [ "${1:-}" = "" ]; then
  echo "usage: ARTEX_TOKEN=<jwt> $0 \"<goal text>\" [scope-ip-or-cidr ...]" >&2
  exit 2
fi
if [ "${ARTEX_TOKEN:-}" = "" ]; then
  echo "error: ARTEX_TOKEN is required (get it from POST /api/auth/login)" >&2
  exit 2
fi

GOAL="$1"; shift
SCOPES=("$@")  # remaining args = target IPs/CIDRs to add as operator scope

# Build the task JSON (goal + inline CVE allow-rules) with python for safe quoting.
BODY="$(GOAL="$GOAL" PROFILE="$PROFILE" TURBO="$TURBO" CVE_DOMAINS="$CVE_DOMAINS" python3 -I -c '
import json, os
rules = [{"enabled": True, "action": "allow", "kind": "domain_suffix",
          "pattern": d, "note": "external CVE/advisory lookup"}
         for d in os.environ["CVE_DOMAINS"].split()]
print(json.dumps({
    "name": "engagement",
    "description": "Engagement task (CVE/advisory egress pre-approved).",
    "goal": os.environ["GOAL"],
    "llm_profile_id": int(os.environ["PROFILE"]),
    "turbo": os.environ["TURBO"].lower() == "true",
    "intercept_rules": rules,
}))')"

echo "Creating task at $ARTEX_URL …"
RESP="$(curl -fsS -m20 "$ARTEX_URL/api/tasks" \
  -H "Authorization: Bearer $ARTEX_TOKEN" -H 'Content-Type: application/json' \
  --data-binary "$BODY")"
TID="$(printf '%s' "$RESP" | python3 -I -c 'import sys,json; print(json.load(sys.stdin).get("id",""))')"
if [ "$TID" = "" ]; then
  echo "task creation failed:" >&2; printf '%s\n' "$RESP" >&2; exit 1
fi
echo "task #$TID created with CVE allow-rules: $CVE_DOMAINS"

# Add any target scope entries (these ARE the targets under test).
for s in "${SCOPES[@]:-}"; do
  [ -z "$s" ] && continue
  curl -fsS -m10 "$ARTEX_URL/api/tasks/$TID/scope" \
    -H "Authorization: Bearer $ARTEX_TOKEN" -H 'Content-Type: application/json' \
    --data-binary "$(S="$s" python3 -I -c 'import os,json; print(json.dumps({"kind":"ip","value":os.environ["S"],"reason":"engagement target"}))')" \
    -o /dev/null -w "  scope + $s -> HTTP %{http_code}\n" || true
done

cat <<EOF

Next:
  • Start it:   curl -fsS -X POST $ARTEX_URL/api/tasks/$TID/control \\
                     -H "Authorization: Bearer \$ARTEX_TOKEN" -H 'Content-Type: application/json' \\
                     --data-binary '{"action":"resume"}'
  • Confirm egress allowlist (what the proxy started with + recent allow/deny):
                curl -fsS $ARTEX_URL/api/tasks/$TID/egress -H "Authorization: Bearer \$ARTEX_TOKEN"
EOF
