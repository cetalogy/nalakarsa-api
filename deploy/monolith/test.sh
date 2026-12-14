#!/bin/bash
set -euo pipefail
name=nala-ci-$$
cleanup() {
  docker rm -fv "$name-api" "$name-db" >/dev/null 2>&1 || true
  docker network rm "$name" >/dev/null
}
docker network create "$name" >/dev/null
trap cleanup EXIT
export POSTGRES_PASSWORD=$(openssl rand -hex 24)
export JWT_SECRET=$(openssl rand -hex 32)
export JWT_REFRESH_SECRET=$(openssl rand -hex 32)
export DB_PASSWORD=$POSTGRES_PASSWORD
docker run -d --name "$name-db" --network "$name" -e POSTGRES_PASSWORD -e POSTGRES_DB=nalakarsa postgres:15-alpine >/dev/null
opts=(--network "$name" -e DB_HOST="$name-db" -e DB_PASSWORD -e JWT_SECRET -e JWT_REFRESH_SECRET -e DB_AUTO_MIGRATE=false)
docker run --rm "${opts[@]}" nalakarsa-monolith:ci ./main -bootstrap
docker run -d --name "$name-api" "${opts[@]}" -p 127.0.0.1::8080 nalakarsa-monolith:ci >/dev/null
url=http://$(docker port "$name-api" 8080/tcp)
curl -fsS --retry 10 --retry-all-errors --retry-delay 1 "$url/healthz"
python3 deploy/monolith/test.py "$url/api/v1" "$name-db"
