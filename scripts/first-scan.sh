#!/usr/bin/env bash
# first-scan.sh — "zero to a finding" against the local demo target.
#
# Assumes ARTEX is already up (./run.sh) and the demo target is running
# (docker compose -f demo/docker-compose.demo.yml up -d). It logs in, creates a
# task scoped to the demo, starts it, waits, and prints the report. This is the
# onboarding helper for gap #6 — it never touches anything but the loopback demo.
#
# Required env:
#   ARTEX_URL       default http://127.0.0.1:8787
#   ARTEX_USER      operator username
#   ARTEX_PASSWORD  operator password
# Optional:
#   TARGET_URL      default http://127.0.0.1:3000  (the demo target)
#   WAIT_SECONDS    default 900
set -euo pipefail

ARTEX_URL="${ARTEX_URL:-http://127.0.0.1:8787}"
: "${ARTEX_USER:?set ARTEX_USER}"
: "${ARTEX_PASSWORD:?set ARTEX_PASSWORD}"
TARGET_URL="${TARGET_URL:-http://127.0.0.1:3000}"
WAIT_SECONDS="${WAIT_SECONDS:-900}"

echo "Logging in to $ARTEX_URL ..."
TOKEN="$(curl -fsS -X POST "$ARTEX_URL/api/auth/login" \
  -H "Content-Type: application/json" \
  --data-binary "$(jq -nc --arg u "$ARTEX_USER" --arg p "$ARTEX_PASSWORD" \
    '{username:$u,password:$p}')" | jq -r '.token')"
[[ -n "$TOKEN" && "$TOKEN" != "null" ]] || { echo "login failed"; exit 2; }

auth=(-H "Authorization: Bearer $TOKEN")

echo "Creating a task scoped to the demo target: $TARGET_URL"
TASK_ID="$(curl -fsS "${auth[@]}" -H "Content-Type: application/json" \
  -X POST "$ARTEX_URL/api/tasks" \
  --data-binary "$(jq -nc --arg g "Find a vulnerability in the authorized demo target $TARGET_URL" \
    '{description:"ARTEX demo first scan", goal:$g, turbo:true, seed_first_intent:true}')" \
  | jq -r '.id // .task_id // .ID')"
[[ -n "$TASK_ID" && "$TASK_ID" != "null" ]] || { echo "task create failed"; exit 2; }
echo "  task=$TASK_ID"

echo "Starting the scan ..."
curl -fsS "${auth[@]}" -H "Content-Type: application/json" \
  -X POST "$ARTEX_URL/api/tasks/$TASK_ID/control" --data-binary '{"action":"resume"}' >/dev/null || true

echo "Waiting up to ${WAIT_SECONDS}s for a result (watch the panel at $ARTEX_URL) ..."
deadline=$(( $(date +%s) + WAIT_SECONDS ))
while :; do
  state="$(curl -fsS "${auth[@]}" "$ARTEX_URL/api/tasks/$TASK_ID/outcome" | jq -r '.state // .status // "running"')"
  gate="$(curl -fsS "${auth[@]}" "$ARTEX_URL/api/report?task=$TASK_ID&format=gate&fail_on=low")"
  total="$(echo "$gate" | jq -r '.total // 0')"
  echo "  state=$state findings=$total"
  [[ "$total" -gt 0 ]] && break
  case "$state" in finished|done|completed|stopped|failed) break ;; esac
  [[ $(date +%s) -ge $deadline ]] && break
  sleep 15
done

echo
echo "===== Report ====="
curl -fsS "${auth[@]}" "$ARTEX_URL/api/report?task=$TASK_ID&compliance=1"
