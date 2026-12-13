"""Release a tested Timeline tag through the local Nest release command."""
import argparse
import json
import re
import subprocess
import sys
from pathlib import Path
from urllib.request import Request, urlopen

REPO = "cetalogy/nalakarsa-api"
WORKFLOW = "nest-timeline-release.yml"
TARGET = Path("/opt/nalakarsa/timeline")
STATE = Path("/var/lib/nalakarsa-timeline-pull/state.json")


def github(path):
    request = Request(
        f"https://api.github.com/repos/{REPO}/{path}",
        headers={"Accept": "application/vnd.github+json", "User-Agent": "nalakarsa-nest"},
    )
    with urlopen(request, timeout=20) as response:
        return json.load(response)


def save(state):
    temp = STATE.with_suffix(".tmp")
    temp.write_text(json.dumps(state) + "\n")
    temp.replace(STATE)


def poll(check_only):
    state = json.loads(STATE.read_text())
    if not re.fullmatch(r"[0-9a-f]{40}", state["sha"]):
        raise ValueError("No valid last healthy SHA in state.json")
    runs = github(f"actions/workflows/{WORKFLOW}/runs?event=push&per_page=1")["workflow_runs"]
    if not runs:
        print("No Timeline tag run yet")
        return
    run = runs[0]
    tag, sha = run["head_branch"], run["head_sha"]
    if (run["event"] != "push" or run["path"] != f".github/workflows/{WORKFLOW}"
            or run["head_repository"]["full_name"] != REPO
            or not re.fullmatch(r"nest/timeline/[^/\s]+", tag or "")
            or not re.fullmatch(r"[0-9a-f]{40}", sha)):
        raise ValueError("Latest run does not identify a Timeline release")
    print(f"Run {run['id']} attempt {run['run_attempt']}: {tag} {sha} {run['status']} {run['conclusion']}", flush=True)
    if run["status"] != "completed" or run["conclusion"] != "success":
        return
    ticket = (run["id"], run["run_attempt"])
    if ticket <= (state["run"], state["attempt"]):
        if state.get("pending"):
            raise ValueError("Previous deployment attempt requires operator inspection; see runbook")
        return

    # Check this specific attempt. A skipped gate or a superseded tag is ineligible.
    jobs = github(f"actions/runs/{ticket[0]}/attempts/{ticket[1]}/jobs")["jobs"]
    if not any(j["name"] == "ready-for-nest" and j["head_sha"] == sha
               and j["conclusion"] == "success" for j in jobs):
        raise ValueError("Missing successful ready-for-nest gate")
    ref = f"refs/tags/{tag}"
    git = ["git", "-C", str(TARGET / "source")]
    subprocess.run(["git", "check-ref-format", ref], check=True)
    remote = f"https://github.com/{REPO}.git"
    lines = subprocess.check_output(
        [*git, "ls-remote", "--tags", remote, ref, ref + "^{}"], text=True
    ).splitlines()
    refs = {name: oid for oid, name in (line.split("\t") for line in lines)}
    if refs.get(ref + "^{}", refs.get(ref)) != sha:
        raise ValueError("Remote tag no longer matches the tested SHA")
    subprocess.run([*git, "fetch", "--no-tags", remote, "refs/heads/stagging"], check=True)
    for older, newer in ((state["sha"], sha), (sha, "FETCH_HEAD")):
        subprocess.run([*git, "merge-base", "--is-ancestor", older, newer], check=True)
    if check_only:
        print("Release eligible (check only)")
        return
    if sha == state["sha"] and not state.get("pending"):
        print("SHA already recorded healthy")
        state.update(run=ticket[0], attempt=ticket[1])
        save(state)
        return
    state.update(run=ticket[0], attempt=ticket[1], pending=True)
    save(state)
    subprocess.run(
        ["sudo", "-n", "/usr/local/sbin/nalakarsa-release", "timeline", str(TARGET)],
        input=f"{TARGET}\n{sha}\n", text=True, check=True,
    )
    state.update(sha=sha, pending=False)
    save(state)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="validate without deploying")
    try:
        poll(parser.parse_args().check)
    except (OSError, ValueError, KeyError, TypeError, subprocess.CalledProcessError) as exc:
        sys.exit(f"Timeline pull: {exc}")
