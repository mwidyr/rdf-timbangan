#!/usr/bin/env bash
# Dump the production database to backups/timbangan-YYYYmmdd-HHMMSS.sql.gz and keep the newest N.
#
#   ./scripts/backup_db.sh            # keep the last 14 backups (default)
#   KEEP=30 ./scripts/backup_db.sh    # keep the last 30
#
# Restore (stops writes first, replaces the data):
#   docker compose -f docker-compose.prod.yml stop backend
#   gunzip -c backups/<file>.sql.gz | docker compose -f docker-compose.prod.yml exec -T db \
#     sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
#   docker compose -f docker-compose.prod.yml start backend
#
# Schedule it with cron on the server, e.g. every night at 23:30:
#   30 23 * * * cd /opt/rdf-timbangan && ./scripts/backup_db.sh >> backups/backup.log 2>&1
set -euo pipefail

cd "$(dirname "$0")/.."

KEEP="${KEEP:-14}"
COMPOSE_FILES=(-f docker-compose.prod.yml)
[[ -f docker-compose.override.yml ]] && COMPOSE_FILES+=(-f docker-compose.override.yml)

mkdir -p backups
out="backups/timbangan-$(date +%Y%m%d-%H%M%S).sql.gz"

# --clean --if-exists makes the dump restorable over an existing database.
docker compose "${COMPOSE_FILES[@]}" exec -T db \
  sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists' | gzip > "$out"

[[ -s "$out" ]] || { rm -f "$out"; echo "error: backup is empty" >&2; exit 1; }
echo "backup written: $out ($(du -h "$out" | cut -f1))"

# Retention: delete everything but the newest $KEEP files.
ls -1t backups/timbangan-*.sql.gz 2>/dev/null | tail -n +"$((KEEP + 1))" | xargs -r rm -f --
