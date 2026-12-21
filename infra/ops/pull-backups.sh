#!/usr/bin/env bash
# Run on YOUR computer (Git Bash): copies the server's daily backups and the newest dump here, so the data exists somewhere
# that is not the Oracle VM. Usage: pull-backups.sh [destination folder]
set -euo pipefail
DEST="${1:-$HOME/hackathon-backups}"
KEY="${SSH_KEY:-$HOME/.ssh/hackathon_oci}"
HOST="${SERVER:-ubuntu@144.24.140.35}"
mkdir -p "$DEST"
chmod 700 "$DEST"
latest="$(ssh -i "$KEY" -o BatchMode=yes "$HOST" 'ls -1t ~/backups/hackathon-*.dump | head -1')"
scp -i "$KEY" -o BatchMode=yes "$HOST:$latest" "$DEST/"
scp -i "$KEY" -o BatchMode=yes "$HOST:backups/daily-*.dump" "$HOST:backups/env-*" "$DEST/" 2>/dev/null || true
echo "pulled: $(ls "$DEST" | wc -l) files in $DEST"
