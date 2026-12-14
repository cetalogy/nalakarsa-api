#!/bin/bash
set -euo pipefail
umask 077
branch=${1:?stagging or main}
[[ $branch == stagging || $branch == main ]]
cd "$(dirname "$0")"
base=/opt/nalakarsa/monolith
install -d -m 700 "$base"
if [[ -e $base/branch && $(cat "$base/branch") != "$branch" ]]; then
  echo "Refusing to change an existing host's branch" >&2
  exit 1
fi
test -s "$base/service.env"
chmod 600 "$base/service.env"
git init -q --bare "$base/repo.git"
echo "$branch" > "$base/branch"
install -m 600 compose.yaml release.sh "$base/"
if [[ $branch == stagging ]]; then
  install -m 644 nalakarsa-monolith.{service,timer} /etc/systemd/system/
  systemctl daemon-reload
fi
