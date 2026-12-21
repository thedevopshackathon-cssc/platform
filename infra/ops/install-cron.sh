#!/usr/bin/env bash
# Installs the backup job (every 10 minutes) for the current user. Safe to run again.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
line="*/10 * * * * $HERE/backup.sh >> $HOME/backups/backup.log 2>&1"
mkdir -p "$HOME/backups"
( crontab -l 2>/dev/null | grep -v 'infra/ops/backup.sh' || true; echo "$line" ) | crontab -
echo "cron: installed: $line"
