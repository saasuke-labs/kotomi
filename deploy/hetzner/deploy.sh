#!/usr/bin/env bash
# Rebuild and restart Kotomi from the code currently checked out.
# Run on the server from anywhere; CI calls it after `git reset --hard <sha>`.
#   deploy/hetzner/deploy.sh
set -euo pipefail
cd "$(dirname "$0")"

if [ ! -f .env ]; then
  echo "deploy/hetzner/.env is missing; copy .env.example and fill it in first" >&2
  exit 1
fi

# Back up the database first, if Kotomi is already running.
if [ -n "$(docker compose ps -q --status running kotomi 2>/dev/null)" ]; then
  ./backup.sh
fi

export KOTOMI_VERSION
export KOTOMI_COMMIT
export KOTOMI_BUILD_TIME
KOTOMI_VERSION=$(cat ../../VERSION)
KOTOMI_COMMIT=$(git rev-parse --short HEAD)
KOTOMI_BUILD_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ)

docker compose up -d --build --remove-orphans

echo "waiting for Kotomi to answer /healthz..."
for _ in $(seq 1 30); do
  if docker compose exec -T kotomi wget -qO- http://localhost:8080/healthz >/dev/null 2>&1; then
    echo "Kotomi ${KOTOMI_VERSION} (${KOTOMI_COMMIT}) is up"
    docker image prune -f >/dev/null
    exit 0
  fi
  sleep 2
done

echo "Kotomi did not become healthy; recent logs:" >&2
docker compose logs --tail=50 kotomi >&2
exit 1
