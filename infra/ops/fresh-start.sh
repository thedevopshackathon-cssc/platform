#!/usr/bin/env bash
# Clears all test data so the real contest starts clean (see fresh-start.sql for exactly what goes and what stays).
#
#   ./fresh-start.sh                                   shows what would be deleted, changes nothing
#   ./fresh-start.sh --confirm "wipe devopshackathon.dev"    takes a backup, then clears everything
#
# The backup is copied to ~/backups/before-fresh-start-<time>.dump, which no cleanup ever deletes. To undo, see RUNBOOK.md.
# Settings for testing on another database: DB_CONTAINER, DB_USER, DB_NAME, API_CONTAINER, DOCKER_CMD,
# HK_SKIP_BACKUP=1, HK_SKIP_RESTART=1.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DB_CONTAINER="${DB_CONTAINER:-hackathon-db-1}"
DB_USER="${DB_USER:-hackathon}"
DB_NAME="${DB_NAME:-hackathon}"
API_CONTAINER="${API_CONTAINER:-hackathon-api-1}"
DOCKER_CMD="${DOCKER_CMD:-sudo docker}"
BACKUP_DIR="${BACKUP_DIR:-$HOME/backups}"
PHRASE="wipe devopshackathon.dev"

sql() {
  $DOCKER_CMD exec -i "$DB_CONTAINER" psql -U "$DB_USER" -d "$DB_NAME" -tA -v ON_ERROR_STOP=1 "$@"
}

counts() {
  echo "  teams:            $(sql -c 'SELECT count(*) FROM teams')"
  echo "  people:           $(sql -c 'SELECT count(*) FROM members')"
  echo "  score entries:    $(sql -c 'SELECT count(*) FROM score_entries')"
  echo "  releases:         $(sql -c 'SELECT count(*) FROM releases')"
  echo "  announcements:    $(sql -c 'SELECT count(*) FROM announcements')"
  echo "  audit entries:    $(sql -c 'SELECT count(*) FROM audit_log')"
  echo "  admin accounts:   $(sql -c 'SELECT count(*) FROM admin_users') (kept)"
  echo "  challenges:       $(sql -c 'SELECT count(*) FROM challenges') (kept)"
  echo "  round 1 and 2:    $(sql -c "SELECT string_agg(status, ' / ' ORDER BY round) FROM round_state")"
  echo "  registration:     $(sql -c "SELECT CASE WHEN value = 'true' THEN 'open' ELSE 'closed' END FROM settings WHERE key = 'registration_open'")"
}

# Without the exact phrase nothing is changed, so a stray run or a typo is harmless.
if [ "${1:-}" != "--confirm" ] || [ "${2:-}" != "$PHRASE" ]; then
  echo "This would clear the database named '$DB_NAME'. Right now it holds:"
  counts
  echo
  echo "Nothing was changed. To go ahead, run:"
  echo "  ./fresh-start.sh --confirm \"$PHRASE\""
  exit 2
fi

echo "Before:"
counts

# A backup nobody deletes, taken first. If it fails, nothing is cleared.
if [ "${HK_SKIP_BACKUP:-0}" != "1" ]; then
  "$HERE/backup.sh"
  newest="$(ls -t "$BACKUP_DIR"/hackathon-*.dump | head -1)"
  keep="$BACKUP_DIR/before-fresh-start-$(date -u +%Y%m%d-%H%M%S).dump"
  cp "$newest" "$keep"
  echo "Backup kept for good: $keep"
fi

# The wipe is one transaction: it all happens or none of it does.
sql < "$HERE/fresh-start.sql" > /dev/null
echo "Cleared."

# The API remembers who is working on what, and the leaderboard, in memory. A restart makes it forget.
if [ "${HK_SKIP_RESTART:-0}" != "1" ]; then
  $DOCKER_CMD restart "$API_CONTAINER" > /dev/null
  echo "API restarted."
fi

echo
echo "After:"
counts
echo
echo "Next: log in to the admin (your login still works), check the challenge list, and open registration when you are ready."
