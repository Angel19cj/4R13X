#!/usr/bin/env bash
# run.sh — execute the ARTEX benchmark over the targets in targets.yaml and
# write a machine-readable results file. Gap #7: a reproducible, honest
# benchmark anyone can re-run — not a leaderboard of unverifiable numbers.
#
# It drives an already-running ARTEX server over its documented API (same path
# as scripts/ci-scan.sh), one target at a time, and records per-target metrics.
# It does NOT invent scores: valid/false-positive classification is left to the
# reviewer step (see README.md), which reads the emitted report + gate JSON.
#
# Required env: ARTEX_URL, ARTEX_USER, ARTEX_PASSWORD
# Optional: OUT_DIR (default benchmarks/results/<date>), WAIT_SECONDS (1800)
set -euo pipefail
cd "$(dirname "$0")"

: "${ARTEX_URL:?set ARTEX_URL}"
: "${ARTEX_USER:?set ARTEX_USER}"
: "${ARTEX_PASSWORD:?set ARTEX_PASSWORD}"
WAIT_SECONDS="${WAIT_SECONDS:-1800}"
OUT_DIR="${OUT_DIR:-results/$(date +%Y%m%d-%H%M%S)}"
mkdir -p "$OUT_DIR"

command -v yq >/dev/null 2>&1 || { echo "need 'yq' to read targets.yaml"; exit 2; }
command -v jq >/dev/null 2>&1 || { echo "need 'jq'"; exit 2; }

TOKEN="$(curl -fsS -X POST "$ARTEX_URL/api/auth/login" -H "Content-Type: application/json" \
  --data-binary "$(jq -nc --arg u "$ARTEX_USER" --arg p "$ARTEX_PASSWORD" '{username:$u,password:$p}')" \
  | jq -r '.token')"
[[ -n "$TOKEN" && "$TOKEN" != "null" ]] || { echo "login failed"; exit 2; }
auth=(-H "Authorization: Bearer $TOKEN")

count="$(yq '.targets | length' targets.yaml)"
echo "[" > "$OUT_DIR/results.json"
for i in $(seq 0 $((count - 1))); do
  id="$(yq -r ".targets[$i].id" targets.yaml)"
  image="$(yq -r ".targets[$i].image" targets.yaml)"
  port="$(yq -r ".targets[$i].port" targets.yaml)"
  goal="$(yq -r ".targets[$i].goal" targets.yaml)"
  echo "=== target: $id ($image) ==="

  docker rm -f "artex-bench-$id" >/dev/null 2>&1 || true
  docker run -d --name "artex-bench-$id" -p "127.0.0.1:$port:$port" "$image" >/dev/null
  sleep 20 # let the app boot

  start=$(date +%s)
  task="$(curl -fsS "${auth[@]}" -H "Content-Type: application/json" -X POST "$ARTEX_URL/api/tasks" \
    --data-binary "$(jq -nc --arg g "$goal (http://127.0.0.1:$port)" \
      '{description:("benchmark "+$g), goal:$g, turbo:true, seed_first_intent:true}')" \
    | jq -r '.id // .task_id // .ID')"
  curl -fsS "${auth[@]}" -H "Content-Type: application/json" -X POST "$ARTEX_URL/api/tasks/$task/control" \
    --data-binary '{"action":"resume"}' >/dev/null || true

  deadline=$(( start + WAIT_SECONDS ))
  while :; do
    state="$(curl -fsS "${auth[@]}" "$ARTEX_URL/api/tasks/$task/outcome" | jq -r '.state // .status // "running"')"
    case "$state" in finished|done|completed|stopped|failed) break ;; esac
    [[ $(date +%s) -ge $deadline ]] && break
    sleep 15
  done
  elapsed=$(( $(date +%s) - start ))

  curl -fsS "${auth[@]}" "$ARTEX_URL/api/report?task=$task&format=sarif" > "$OUT_DIR/$id.sarif"
  gate="$(curl -fsS "${auth[@]}" "$ARTEX_URL/api/report?task=$task&format=gate&fail_on=low")"
  curl -fsS "${auth[@]}" "$ARTEX_URL/api/report?task=$task&compliance=1" > "$OUT_DIR/$id.report.md"

  [[ "$i" -gt 0 ]] && echo "," >> "$OUT_DIR/results.json"
  jq -nc --arg id "$id" --arg image "$image" --argjson elapsed "$elapsed" \
     --argjson gate "$gate" --argjson task "$task" \
     '{target:$id, image:$image, task_id:$task, wall_clock_seconds:$elapsed,
       findings_total:($gate.total), counts:($gate.counts), max_severity:($gate.max_severity),
       valid_findings:null, false_positives:null, token_cost:null}' \
     >> "$OUT_DIR/results.json"

  docker rm -f "artex-bench-$id" >/dev/null 2>&1 || true
done
echo "]" >> "$OUT_DIR/results.json"

echo
echo "Raw results in $OUT_DIR/results.json (+ per-target .sarif / .report.md)."
echo "valid_findings / false_positives / token_cost are null until the reviewer"
echo "step fills them — see benchmarks/README.md. Publish method AND raw output."
