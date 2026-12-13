#!/usr/bin/env bash
# Installed on the target. stdin: expected deployment directory, then full commit SHA.
set -euo pipefail
umask 077
die() { echo "$*" >&2; exit 1; }

[[ $# -ge 2 && $# -le 3 ]] || die 'usage: release SERVICE DIRECTORY [rollback]'
service=$1
dir=$2
mode=${3:-deploy}
case "$service" in identity|community|timeline|gateway) ;; *) die 'unknown service';; esac
case "$mode" in deploy|rollback) ;; *) die 'unknown operation';; esac
IFS= read -r requested
IFS= read -r sha
[[ "$requested" == "$dir" && "$dir" == /* && "$sha" =~ ^[0-9a-f]{40}$ ]] || die 'directory or full commit SHA invalid'
cd "$dir"
exec 9>".release.lock"
flock -w 900 9 || die 'another release is in progress'

export GIT_TERMINAL_PROMPT=0
export RELEASE_SHA=$sha
image="nalakarsa-$service:$sha"
compose=(docker compose -p "nalakarsa-$service" --env-file network.env -f compose.yaml)
git_source=(sudo -n -H -u userdev git -C "$dir/source")
env_files=(service.env)
if [[ "$service" != gateway ]]; then env_files+=(migrate.env); fi
for file in "${env_files[@]}"; do
  [[ -s "$file" ]] || die "missing $file"
  if grep -Eq '^[A-Za-z_][A-Za-z0-9_]*=.*<[A-Z_]+>' "$file"; then die "unfilled placeholder in $file"; fi
done

if [[ "$service" != gateway ]]; then
  python3 - "$service" <<'PYDB'
from pathlib import Path
import sys
from urllib.parse import unquote, urlsplit

service = sys.argv[1]
targets = []
for path, key, role in [("service.env", "DATABASE_URL", "app"), ("migrate.env", "MIGRATION_DATABASE_URL", "migrator")]:
    values = [line[len(key)+1:] for line in Path(path).read_text().splitlines() if line.startswith(key + "=")]
    try:
        url, = map(urlsplit, values)
        valid = (url.scheme in ("postgres", "postgresql") and url.hostname and
                 unquote(url.username or "") == f"{service}_{role}" and url.password and
                 unquote(url.path) == f"/nalakarsa_{service}")
        targets.append((url.hostname, url.port or 5432))
    except ValueError:
        valid = False
    if not valid:
        sys.exit(f"Unexpected database or role in {path}")
if targets[0] != targets[1]:
    sys.exit("Runtime and migrator point to different database servers")
PYDB
fi

"${compose[@]}" --profile migration config -q
if [[ "$service" == gateway ]]; then
  # Read only the published port from the rendered model. Keep env values out of logs.
  port=$("${compose[@]}" config --no-env-resolution --format json |
    python3 -c 'import json,sys; p,=json.load(sys.stdin)["services"]["gateway"]["ports"]; assert p["host_ip"]=="127.0.0.1" and p["target"]==8080; print(int(p["published"]))')
  old=$("${compose[@]}" ps -q gateway)
  if [[ -z "$old" ]] || ! docker port "$old" 8080/tcp | grep -Fxq "127.0.0.1:$port"; then
    python3 -c 'import socket,sys; s=socket.socket(); s.bind(("127.0.0.1",int(sys.argv[1])))' "$port" || die "port $port occupied"
    bindings=$(docker ps --format '{{.Ports}}')
    if grep -Eq ":${port}->" <<<"$bindings"; then die "Docker port $port occupied"; fi
  fi
fi

if [[ "$mode" == rollback ]]; then
  image_id=$(docker image inspect "$image" --format '{{.Id}}')
  grep -Fxq "$sha $image_id" releases.log || die 'rollback requires the image from a recorded healthy release'
else
  "${git_source[@]}" fetch --no-tags origin '+refs/heads/stagging:refs/remotes/origin/stagging'
  "${git_source[@]}" merge-base --is-ancestor "$sha" refs/remotes/origin/stagging || die 'commit outside stagging'
  if ! docker image inspect "$image" >/dev/null 2>&1; then
    "${git_source[@]}" archive --format=tar "$sha" |
      docker build --build-arg "SERVICE=$service" --label "org.opencontainers.image.revision=$sha" -t "$image" -
  fi
  image_id=$(docker image inspect "$image" --format '{{.Id}}')
  revision=$(docker image inspect "$image" --format '{{with .Config.Labels}}{{index . "org.opencontainers.image.revision"}}{{end}}')
  if [[ "$revision" != "$sha" ]]; then
    # The operator may adopt the known pre-CD Identity build at bootstrap.
    [[ -z "$revision" && "$service:$sha" == identity:be223aacee443cb0bb76439009e1482c8b1486a1 ]] ||
      die 'existing image has no matching revision label'
    baseline_id=$(docker image inspect nalakarsa-identity:be223aa --format '{{.Id}}')
    [[ "$image_id" == "$baseline_id" ]] || die 'bootstrap Identity image does not match inspected baseline'
  fi
fi

echo "Target $service $sha $image_id"
if [[ -s releases.log ]]; then printf 'Last healthy: '; tail -1 releases.log; fi
if [[ "$service" != gateway ]]; then
  docker run --rm --network none --entrypoint sh \
    --mount "type=bind,src=$dir/keys/identity-public.pem,dst=/run/secrets/identity-public.pem,readonly" \
    "$image" -ec 'test -r /run/secrets/identity-public.pem'
  if [[ "$service" == identity ]]; then
    docker run --rm --network none --entrypoint sh \
      --mount "type=bind,src=$dir/keys/identity-private.pem,dst=/run/secrets/identity-private.pem,readonly" \
      "$image" -ec 'test -r /run/secrets/identity-private.pem'
  fi
  if [[ "$mode" == deploy ]]; then
    if ! "${compose[@]}" run --rm --no-deps -T migrate >migration-last.log 2>&1; then
      die "migration failed; inspect $dir/migration-last.log locally"
    fi
  fi
fi

"${compose[@]}" up -d --wait --wait-timeout 120 --no-deps --no-build --pull never "$service"
cid=$("${compose[@]}" ps -q "$service")
actual=$(docker inspect --format '{{.Image}} {{.State.Health.Status}}' "$cid")
[[ "$actual" == "$image_id healthy" ]] || die "unexpected image or health for $service"
printf '%s %s\n' "$sha" "$image_id" >> releases.log
echo "Healthy $service $sha $image_id"
