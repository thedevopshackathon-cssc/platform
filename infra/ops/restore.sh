#!/usr/bin/env bash
# Restores a dump made by backup.sh.
#   restore.sh drill <dump>     restores into a throwaway database container and counts the teams. Changes nothing real.
#   restore.sh live <dump>      REPLACES the live database with the dump: stops the api, restores, starts the api again.
# Run a drill before the event, and again on the new server after a move.
set -euo pipefail

mode="${1:-}"
dump="${2:-}"
PLATFORM="${PLATFORM_DIR:-$HOME/platform}"
if [ -z "$mode" ] || [ ! -f "$dump" ]; then
  echo "usage: restore.sh drill|live <dump file>" >&2
  exit 2
fi

compose() { sudo docker compose -f "$PLATFORM/infra/docker-compose.yml" --env-file "$PLATFORM/infra/.env" "$@"; }

if [ "$mode" = "drill" ]; then
  name="restore-drill-$$"
  trap 'sudo docker rm -f "$name" > /dev/null 2>&1 || true' EXIT
  sudo docker run -d --name "$name" -e POSTGRES_PASSWORD=drill -e POSTGRES_DB=hackathon postgres:16-alpine > /dev/null
  for _ in $(seq 1 30); do
    sudo docker exec "$name" pg_isready -U postgres -d hackathon > /dev/null 2>&1 && break
    sleep 1
  done
  sudo docker exec -i "$name" pg_restore -U postgres -d hackathon --no-owner --exit-on-error < "$dump"
  teams="$(sudo docker exec "$name" psql -U postgres -d hackathon -tA -c 'select count(*) from teams')"
  scores="$(sudo docker exec "$name" psql -U postgres -d hackathon -tA -c 'select count(*) from score_entries')"
  echo "drill: restored OK: $teams teams, $scores score entries"
  exit 0
fi

if [ "$mode" = "live" ]; then
  read -r -p "This REPLACES the live database with $dump. Type RESTORE to continue: " answer
  [ "$answer" = "RESTORE" ] || { echo "cancelled"; exit 1; }
  compose stop api web
  sudo docker exec hackathon-db-1 psql -U hackathon -d postgres -c 'DROP DATABASE hackathon WITH (FORCE)' -c 'CREATE DATABASE hackathon OWNER hackathon'
  sudo docker exec -i hackathon-db-1 pg_restore -U hackathon -d hackathon --no-owner --exit-on-error < "$dump"
  compose start api web
  echo "restore: done. Check the site and the leaderboard."
  exit 0
fi

echo "unknown mode $mode" >&2
exit 2
