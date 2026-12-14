#!/bin/bash
# Install as root in /opt/nalakarsa/monolith, separately from the fetched tree.
set -euo pipefail
umask 077
cd /opt/nalakarsa/monolith
exec 9>release.lock
flock -n 9 || exit 1
branch=$(cat branch)
mode=${1:-pull}
repo=https://github.com/cetalogy/nalakarsa-api.git
api=https://api.github.com/repos/cetalogy/nalakarsa-api/actions/workflows/monolith.yml/runs
gitrepo() { git --git-dir=repo.git "$@"; }
compose() { REV="$1" docker compose -p nalakarsa-monolith -f compose.yaml "${@:2}"; }
[[ $branch == stagging || $branch == main ]]
previous=$(cat current 2>/dev/null || true)
if [[ $mode == rollback ]]; then
  rev=${2:?specify a previously healthy revision}
  [[ $rev =~ ^[0-9a-f]{40}$ ]]
  grep -Fxq "$rev" healthy
  docker image inspect "nalakarsa-monolith:$rev" >/dev/null
else
  [[ $mode == pull || $mode == bootstrap ]]
  [[ $branch == stagging || -n ${2:-} ]] || { echo 'main requires an explicit audited SHA'; exit 1; }
  gitrepo fetch -q --no-tags "$repo" "refs/heads/$branch"
  rev=$(gitrepo rev-parse FETCH_HEAD)
  [[ $rev == "${2:-$rev}" ]] || { echo 'Branch moved'; exit 1; }
  if [[ $mode == pull && $rev == "$previous" ]]; then
    curl -fsS --max-time 5 http://127.0.0.1:18081/healthz
    exit 0
  fi
  curl -fsS --max-time 20 "$api?branch=$branch&event=push&head_sha=$rev&per_page=1" |
    python3 -c '
import json, sys
runs = json.load(sys.stdin)["workflow_runs"]
if not runs:
    sys.exit("No CI run yet")
r = runs[0]
print("CI", r["id"], r["status"], r["conclusion"])
if (r["head_sha"], r["head_branch"], r["event"], r["status"], r["conclusion"], r["head_repository"]["full_name"]) != (sys.argv[1], sys.argv[2], "push", "completed", "success", "cetalogy/nalakarsa-api"):
    sys.exit("No successful CI for this revision")' "$rev" "$branch"
  gitrepo archive "$rev" Dockerfile .dockerignore main.go go.mod go.sum internal seed |
    docker build -q -t "nalakarsa-monolith:$rev" -
  [[ $(git ls-remote --exit-code "$repo" "refs/heads/$branch" | cut -f1) == "$rev" ]]
  if [[ $mode == bootstrap ]]; then
    [[ -z $previous ]]
    compose "$rev" run --rm --no-deps api ./main -bootstrap
    exit 0
  fi
fi
if compose "$rev" up -d --wait --wait-timeout 60 &&
   curl -fsS --max-time 5 http://127.0.0.1:18081/healthz &&
   curl -fsS --max-time 10 'http://127.0.0.1:18081/api/v1/discussions?limit=1' >/dev/null; then
  echo "$rev" >> healthy
  echo "$rev" > current.next
  mv current.next current
  echo "Healthy $rev"
else
  if [[ -n $previous ]]; then
    echo "Restoring $previous"
    compose "$previous" up -d --wait --wait-timeout 60
  fi
  exit 1
fi
