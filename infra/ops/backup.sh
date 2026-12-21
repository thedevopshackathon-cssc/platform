#!/usr/bin/env bash
# Dumps the database to ~/backups. Run on the server by cron every 10 minutes (see install-cron.sh).
#   hackathon-<time>.dump  every run, kept 2 days
#   daily-<date>.dump      the first run of each day, kept 30 days
#   env-<date>             a copy of infra/.env (it holds the session secret, which every team's machine depends on), mode 600
# A dump is only kept if it is a complete, readable file; a failed run leaves the previous dumps alone.
set -euo pipefail

BACKUP_DIR="${BACKUP_DIR:-$HOME/backups}"
PLATFORM="${PLATFORM_DIR:-$HOME/platform}"
DB_CONTAINER="${DB_CONTAINER:-hackathon-db-1}"
mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR"

stamp="$(date -u +%Y%m%d-%H%M%S)"
day="$(date -u +%Y%m%d)"
partial="$BACKUP_DIR/.partial-$stamp"

# Custom format is compressed and lets pg_restore pick what to restore.
sudo docker exec "$DB_CONTAINER" pg_dump -U hackathon -d hackathon --format=custom > "$partial"

# A dump that pg_restore cannot list is broken; do not keep it.
if ! sudo docker exec -i "$DB_CONTAINER" pg_restore --list < "$partial" > /dev/null; then
  rm -f "$partial"
  echo "backup: the dump is unreadable, nothing kept" >&2
  exit 1
fi

mv "$partial" "$BACKUP_DIR/hackathon-$stamp.dump"
if [ ! -f "$BACKUP_DIR/daily-$day.dump" ]; then
  cp "$BACKUP_DIR/hackathon-$stamp.dump" "$BACKUP_DIR/daily-$day.dump"
  (umask 077 && cp "$PLATFORM/infra/.env" "$BACKUP_DIR/env-$day")
fi

# Pruning.
find "$BACKUP_DIR" -name 'hackathon-*.dump' -mmin +2880 -delete
find "$BACKUP_DIR" \( -name 'daily-*.dump' -o -name 'env-*' \) -mtime +30 -delete
echo "backup: saved hackathon-$stamp.dump ($(du -h "$BACKUP_DIR/hackathon-$stamp.dump" | cut -f1))"
