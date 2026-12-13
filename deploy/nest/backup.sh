#!/usr/bin/env bash
# Run with sudo on the Nest database host before a schema-changing release.
set -euo pipefail
umask 077
service=${1:?choose identity, community or timeline}
case "$service" in identity|community|timeline) ;; *) exit 2;; esac
database="nalakarsa_$service"
pg=$(docker ps -q --filter label=com.docker.compose.project=nalakarsa-postgres \
  --filter label=com.docker.compose.service=nalakarsa-postgres)
[[ -n "$pg" && "$pg" != *$'\n'* ]] || { echo 'Expected one running Nalakarsa PostgreSQL container' >&2; exit 1; }

dir=/opt/nalakarsa/infrastructure/backups
partial=$(mktemp "$dir/$database-$(date -u +%Y%m%dT%H%M%SZ)-XXXXXX")
trap 'rm -f "$partial"' EXIT
docker exec "$pg" sh -ec 'export PGPASSWORD="${POSTGRES_PASSWORD:-}"; exec pg_dump -U "${POSTGRES_USER:-postgres}" -Fc -d "$1"' sh "$database" > "$partial"
docker exec -i "$pg" pg_restore --list < "$partial" > /dev/null
mv "$partial" "$partial.dump"
printf 'Backup %s\n' "$partial.dump"
sha256sum "$partial.dump"
