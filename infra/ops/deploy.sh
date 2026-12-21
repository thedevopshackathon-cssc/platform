#!/usr/bin/env bash
# Builds the images with a time tag, switches the stack to them, and checks the api is healthy. If it is not, it goes back to
# the previous tag by itself. The tag is written to infra/.env, so a plain "docker compose up -d" later keeps the same version.
#   deploy.sh               build the code now in ~/platform and switch to it
#   deploy.sh --rollback    switch back to the previous version without building
#   deploy.sh --list        show the versions that can be rolled back to
set -euo pipefail

PLATFORM="${PLATFORM_DIR:-$HOME/platform}"
ENV_FILE="$PLATFORM/infra/.env"
HISTORY="$HOME/.deploy-history"
touch "$HISTORY"
compose() { sudo docker compose -f "$PLATFORM/infra/docker-compose.yml" --env-file "$ENV_FILE" "$@"; }

current_tag() { grep -E '^HK_IMAGE_TAG=' "$ENV_FILE" | tail -1 | cut -d= -f2 || true; }

set_tag() {
  if grep -qE '^HK_IMAGE_TAG=' "$ENV_FILE"; then
    sed -i -E "s/^HK_IMAGE_TAG=.*/HK_IMAGE_TAG=$1/" "$ENV_FILE"
  else
    printf '\nHK_IMAGE_TAG=%s\n' "$1" >> "$ENV_FILE"
  fi
}

# The api answers its own health check once the database and the challenge files load.
wait_healthy() {
  for _ in $(seq 1 40); do
    status="$(sudo docker inspect -f '{{.State.Health.Status}}' hackathon-api-1 2>/dev/null || echo none)"
    [ "$status" = "healthy" ] && return 0
    sleep 3
  done
  return 1
}

case "${1:-}" in
  --list)
    echo "current: $(current_tag)"
    tail -n 10 "$HISTORY"
    exit 0
    ;;
  --rollback)
    previous="$(grep -v "^$(current_tag)$" "$HISTORY" | tail -1 || true)"
    [ -n "$previous" ] || { echo "deploy: no earlier version recorded" >&2; exit 1; }
    echo "deploy: rolling back $(current_tag) -> $previous"
    set_tag "$previous"
    compose up -d --no-build
    wait_healthy && echo "deploy: rolled back, api healthy" || { echo "deploy: api not healthy after rollback" >&2; exit 1; }
    exit 0
    ;;
esac

previous="$(current_tag)"
tag="$(date -u +%Y%m%d-%H%M%S)"
echo "deploy: building $tag (this takes a few minutes)"
# The tag goes into infra/.env before the build: compose runs under sudo, which would drop a variable set on this command line.
set_tag "$tag"
if ! compose build; then
  echo "deploy: the build failed, keeping ${previous:-local}" >&2
  set_tag "${previous:-local}"
  exit 1
fi
compose up -d --no-build
if wait_healthy; then
  [ -n "$previous" ] && echo "$previous" >> "$HISTORY"
  echo "$tag" >> "$HISTORY"
  echo "deploy: $tag is live and healthy (previous: ${previous:-none})"
else
  echo "deploy: the new version is not healthy, going back to ${previous:-local}" >&2
  set_tag "${previous:-local}"
  compose up -d --no-build
  exit 1
fi
