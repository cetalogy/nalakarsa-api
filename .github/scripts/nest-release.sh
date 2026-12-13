#!/usr/bin/env bash
set -euo pipefail
: "${DEPLOY_HOST:?}" "${DEPLOY_PORT:?}" "${DEPLOY_USER:?}" "${DEPLOY_DIR:?}" "${DEPLOY_KEY:?}" "${KNOWN_HOSTS:?}"
[[ "$DEPLOY_PORT" =~ ^[0-9]+$ && "$DEPLOY_HOST" =~ ^[a-zA-Z0-9][a-zA-Z0-9.-]*$ ]]
[[ "$DEPLOY_USER" =~ ^[a-z_][a-z0-9_-]*$ && "$DEPLOY_DIR" =~ ^/[a-zA-Z0-9_./-]+$ ]]
umask 077
key=$(mktemp)
hosts=$(mktemp)
trap 'rm -f "$key" "$hosts"' EXIT
printf '%s\n' "$DEPLOY_KEY" > "$key"
printf '%s\n' "$KNOWN_HOSTS" > "$hosts"
printf '%s\n' "$DEPLOY_DIR" "$GITHUB_SHA" | ssh -T -i "$key" -p "$DEPLOY_PORT" \
  -o BatchMode=yes -o IdentitiesOnly=yes -o ConnectTimeout=15 \
  -o StrictHostKeyChecking=yes -o UserKnownHostsFile="$hosts" \
  "$DEPLOY_USER@$DEPLOY_HOST"
