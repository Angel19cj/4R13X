#!/usr/bin/env bash
# ci-scan.sh — drive a headless ARTEX scan against a running server and gate a CI
# pipeline on the result. Gap #2: "ARTEX as a PR gate".
#
# It talks only to the documented HTTP API of an already-running ARTEX server
# (the ghcr image, started by action.yml or your own compose). It does NOT embed
# ARTEX or clone anything over the network itself — the governance model is
# unchanged: scope + deny-list + budgets stand in for the human approval that a
# CI run has no one to give, and intrusive actions stay denied unless the
# workflow opts in.
#
# Required env:
#   ARTEX_URL        base URL of the running server (e.g. http://127.0.0.1:8787)
#   ARTEX_USER       operator username
#   ARTEX_PASSWORD   operator password (from a repo secret, never the YAML)
# Optional env:
#   ARTEX_GOAL       task goal (default: a read-only surface review)
#   ARTEX_TARGET_ZIP path to a zip of the checkout to ingest as the surface
#   ARTEX_ONLY_PATHS newline- or comma-separated changed files (diff-scope)
#   ARTEX_FAIL_ON    severity that fails the gate: critical|high|medium|low
#   ARTEX_SARIF_OUT  where to write SARIF (default: artex.sarif)
#   ARTEX_TIMEOUT    seconds to wait for the scan to finish (default: 1800)
set -euo pipefail

: "${ARTEX_URL:?set ARTEX_URL}"
: "${ARTEX_USER:?set ARTEX_USER}"
: "${ARTEX_PASSWORD:?set ARTEX_PASSWORD}"
GOAL="${ARTEX_GOAL:-Read-only attack-surface review of the ingested spec/codebase}"
FAIL_ON="${ARTEX_FAIL_ON:-high}"
SARIF_OUT="${ARTEX_SARIF_OUT:-artex.sarif}"
TIMEOUT="${ARTEX_TIMEOUT:-1800}"

api() { # api METHOD PATH [json-body]
  local method="$1" path="$2" body="${3:-}"
  if [[ -n "$body" ]]; then
    curl -fsS -X "$method" "$ARTEX_URL$path" \
      -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
      --data-binary "$body"
  else
    curl -fsS -X "$method" "$ARTEX_URL$path" -H "Authorization: Bearer $TOKEN"
  fi
}

echo "::group::ARTEX login"
TOKEN="$(curl -fsS -X POST "$ARTEX_URL/api/auth/login" \
  -H "Content-Type: application/json" \
  --data-binary "$(jq -nc --arg u "$ARTEX_USER" --arg p "$ARTEX_PASSWORD" \
    '{username:$u,password:$p}')" | jq -r '.token')"
[[ -n "$TOKEN" && "$TOKEN" != "null" ]] || { echo "login failed"; exit 2; }
echo "::endgroup::"

echo "::group::Create task"
# Turbo on so the scan does not block on an approval no one can give in CI; the
# scope/deny-list/budgets of the server config remain the actual guardrails.
TASK_ID="$(api POST /api/tasks "$(jq -nc --arg g "$GOAL" \
  '{description:"ARTEX CI gate", goal:$g, turbo:true, seed_first_intent:true}')" \
  | jq -r '.id // .task_id // .ID')"
[[ -n "$TASK_ID" && "$TASK_ID" != "null" ]] || { echo "task create failed"; exit 2; }
echo "task=$TASK_ID"
echo "::endgroup::"

if [[ -n "${ARTEX_TARGET_ZIP:-}" && -f "${ARTEX_TARGET_ZIP}" ]]; then
  echo "::group::Ingest surface (diff-scoped=${ARTEX_ONLY_PATHS:+yes})"
  ONLY_PATHS_JSON="[]"
  if [[ -n "${ARTEX_ONLY_PATHS:-}" ]]; then
    ONLY_PATHS_JSON="$(printf '%s' "$ARTEX_ONLY_PATHS" | tr ',' '\n' \
      | jq -R . | jq -sc 'map(select(length>0))')"
  fi
  B64="$(base64 -w0 "$ARTEX_TARGET_ZIP" 2>/dev/null || base64 "$ARTEX_TARGET_ZIP" | tr -d '\n')"
  api POST /api/assets/import-surface "$(jq -nc \
    --argjson t "$TASK_ID" --arg a "$B64" --argjson p "$ONLY_PATHS_JSON" \
    '{task_id:$t, archive_base64:$a, only_paths:$p}')" >/dev/null
  echo "::endgroup::"
fi

echo "::group::Run to completion (timeout ${TIMEOUT}s)"
api POST "/api/tasks/$TASK_ID/control" '{"action":"resume"}' >/dev/null || true
deadline=$(( $(date +%s) + TIMEOUT ))
while :; do
  state="$(api GET "/api/tasks/$TASK_ID/outcome" | jq -r '.state // .status // "running"')"
  echo "state=$state"
  case "$state" in
    finished|done|completed|stopped|failed) break ;;
  esac
  [[ $(date +%s) -ge $deadline ]] && { echo "timed out waiting for scan"; break; }
  sleep 15
done
echo "::endgroup::"

echo "::group::Collect SARIF + gate verdict"
api GET "/api/report?task=$TASK_ID&format=sarif" > "$SARIF_OUT"
echo "wrote $SARIF_OUT"
GATE="$(api GET "/api/report?task=$TASK_ID&format=gate&fail_on=$FAIL_ON")"
echo "$GATE" | jq .
echo "::endgroup::"

FAIL="$(echo "$GATE" | jq -r '.fail')"
if [[ "$FAIL" == "true" ]]; then
  echo "ARTEX gate: findings at or above '$FAIL_ON' — failing the check."
  exit 1
fi
echo "ARTEX gate: no findings at or above '$FAIL_ON'."
