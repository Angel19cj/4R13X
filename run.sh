#!/usr/bin/env sh
# ARTEX one-command bring-up — the SAME command on Linux, macOS and Windows
# (Docker Desktop / WSL). It:
#   1. creates .env from .env.example (with generated POSTGRES_PASSWORD and
#      ARTEX_RUNNER_TOKEN) the first time, so there is nothing to edit by hand;
#   2. auto-detects Docker Desktop and layers docker-compose.desktop.yml, so the
#      agent-isolation self-test keeps passing on VM-backed hosts (macOS / Windows
#      / WSL) — no "-f docker-compose.desktop.yml" to remember;
#   3. builds the panel, the runner and the two build-only images (worker + egress
#      proxy), which a plain `docker compose up` does not build (#900);
#   4. starts everything and prints the one-time /setup token.
# It is idempotent: re-run it any time (e.g. after adding an LLM key to .env).
set -eu
cd "$(dirname "$0")"

gen_secret() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 24
  else
    LC_ALL=C tr -dc 'a-f0-9' < /dev/urandom | head -c 48; echo
  fi
}

# Replace the whole "KEY=..." line in .env (keys here contain no regex specials).
set_kv() {
  _tmp=$(mktemp)
  awk -v k="$1" -v v="$2" '$0 ~ "^"k"=" { print k"="v; next } { print }' .env > "$_tmp" && mv "$_tmp" .env
}

if [ ! -f .env ]; then
  echo "==> Creating .env from .env.example with generated secrets"
  cp .env.example .env
  set_kv POSTGRES_PASSWORD "$(gen_secret)"
  set_kv ARTEX_RUNNER_TOKEN "$(gen_secret)"
  echo "    POSTGRES_PASSWORD and ARTEX_RUNNER_TOKEN were generated for you."
  echo "    Optional: add ANTHROPIC_API_KEY (or an OpenAI-compatible endpoint / local Ollama)"
  echo "    to .env so the agent can think, then re-run ./run.sh."
fi

COMPOSE="docker compose -f docker-compose.yml"
OS=$(docker info --format '{{.OperatingSystem}}' 2>/dev/null || echo "")
case "$OS" in
  *"Docker Desktop"*)
    COMPOSE="$COMPOSE -f docker-compose.desktop.yml"
    echo "==> Docker Desktop detected ($OS) — layering docker-compose.desktop.yml (isolation stays enabled)" ;;
  "")
    echo "==> WARNING: could not query the Docker daemon. Is Docker running? Trying the native layout." ;;
  *)
    echo "==> Native Docker host ($OS) — using docker-compose.yml" ;;
esac

echo "==> Building panel + runner (first build can take a while)"
$COMPOSE build artex artex-runner
echo "==> Building build-only images (worker + egress proxy)"
$COMPOSE --profile build-only build artex-worker artex-egress-proxy
echo "==> Starting services"
$COMPOSE up -d

echo
echo "==> ARTEX is coming up at http://localhost:8787"
echo "==> One-time setup token (paste it at /setup):"
sleep 3
$COMPOSE logs artex 2>/dev/null | grep -i "Setup token" | tail -1 \
  || echo "    not printed yet — run: $COMPOSE logs artex | grep 'Setup token'"
