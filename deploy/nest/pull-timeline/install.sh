#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
state_dir=/var/lib/nalakarsa-timeline-pull
target=/opt/nalakarsa/timeline
[[ $(id -u) -eq 0 && -x /usr/local/sbin/nalakarsa-release ]]
id userdev >/dev/null
install -d -m 0700 -o userdev -g "$(id -gn userdev)" "$state_dir"
if [[ ! -e "$state_dir/state.json" ]]; then
  read -r sha image_id < <(tail -1 "$target/releases.log")
  [[ "$sha" =~ ^[0-9a-f]{40}$ && "$image_id" =~ ^sha256:[0-9a-f]{64}$ ]]
  container=$(docker ps -q --filter label=com.docker.compose.project=nalakarsa-timeline \
    --filter label=com.docker.compose.service=timeline)
  [[ "$(docker inspect --format '{{.Image}} {{.State.Health.Status}}' "$container")" == "$image_id healthy" ]] || {
    echo "Timeline currently running does not match last healthy release" >&2
    exit 1
  }
  printf '{"sha":"%s","run":0,"attempt":0,"pending":false}\n' "$sha" |
    sudo -u userdev sh -ec 'umask 077; set -C; cat > "$1"' sh "$state_dir/state.json"
fi
install -d -o root -g root -m 0755 /usr/local/lib/nalakarsa
install -o root -g root -m 0644 pull-timeline.py /usr/local/lib/nalakarsa/pull-timeline.py
install -o root -g root -m 0644 nalakarsa-timeline-pull.{service,timer} /etc/systemd/system/
systemctl daemon-reload
echo "Timeline pull installed. Enable the timer after the operator checks the release."
