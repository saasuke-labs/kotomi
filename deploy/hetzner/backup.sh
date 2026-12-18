#!/usr/bin/env bash
# Consistent SQLite backup of a running Kotomi. Run from deploy/hetzner.
#   ./backup.sh                 # writes ./backups/kotomi-<timestamp>.db.gz
# Keeps the newest 14 backups. Example cron (daily at 03:15):
#   15 3 * * * cd /opt/kotomi/deploy/hetzner && ./backup.sh >> backups/backup.log 2>&1
set -euo pipefail
cd "$(dirname "$0")"

mkdir -p backups
stamp=$(date -u +%Y%m%dT%H%M%SZ)
tmp="/app/data/.backup-${stamp}.db"
out="backups/kotomi-${stamp}.db"

# sqlite3's .backup is safe while the server is writing (WAL mode).
docker compose exec -T kotomi sqlite3 /app/data/kotomi.db ".backup ${tmp}"
docker compose cp "kotomi:${tmp}" "$out"
docker compose exec -T kotomi rm -f "$tmp"

gzip -f "$out"
ls -1t backups/kotomi-*.db.gz | tail -n +15 | xargs -r rm --
echo "wrote ${out}.gz"
