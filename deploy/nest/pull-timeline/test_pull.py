import importlib.util
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("poller", Path(__file__).with_name("pull-timeline.py"))
poller = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = poller
spec.loader.exec_module(poller)


class TimelinePullTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.state = Path(temp.name) / "state.json"
        initial = {"sha": "a" * 40, "run": 3, "attempt": 1, "pending": False}
        self.state.write_text(json.dumps(initial))
        sha = "b" * 40
        tag = "nest/timeline/" + sha[:12]
        self.run_data = {"id": 4, "run_attempt": 1, "status": "completed", "conclusion": "success",
                         "head_sha": sha, "head_branch": tag, "head_repository": {"full_name": poller.REPO},
                         "event": "push", "path": ".github/workflows/" + poller.WORKFLOW}
        self.job = {"head_sha": sha, "name": "ready-for-nest", "conclusion": "success"}
        self.calls = self.mock("subprocess.run")
        self.refs = self.mock("subprocess.check_output", return_value=f"{sha}\trefs/tags/{tag}\n")
        self.mock("STATE", new=self.state)
        self.mock("github", side_effect=lambda path: {"jobs": [self.job]} if path.endswith("/jobs")
                  else {"workflow_runs": [self.run_data]})

    def mock(self, name, **kwargs):
        p = patch(f"{poller.__name__}.{name}", **kwargs)
        result = p.start()
        self.addCleanup(p.stop)
        return result

    def releases(self):
        return [c for c in self.calls.call_args_list if c.args[0][0] == "sudo"]

    def test_success_once_with_annotated_or_lightweight_tag(self):
        self.refs.return_value = self.refs.return_value.replace("b" * 40, "c" * 40) + self.refs.return_value.rstrip() + "^{}\n"
        poller.poll(True)
        self.assertFalse(self.releases())
        poller.poll(False)
        poller.poll(False)
        self.assertEqual(len(self.releases()), 1)
        self.assertEqual(self.releases()[0].kwargs["input"], "/opt/nalakarsa/timeline\n" + "b" * 40 + "\n")
        self.assertEqual(json.loads(self.state.read_text())["sha"], "b" * 40)

    def test_failed_run_skipped_gate_and_moved_tag_never_deploy(self):
        self.run_data["conclusion"] = "failure"
        poller.poll(False)
        self.run_data["conclusion"] = "success"
        self.job["conclusion"] = "skipped"
        with self.assertRaises(ValueError):
            poller.poll(False)
        self.job["conclusion"] = "success"
        self.refs.return_value = ""
        with self.assertRaises(ValueError):
            poller.poll(False)
        self.assertFalse(self.releases())

    def test_reject_wrong_branch_and_non_forward_release(self):
        original = self.run_data["head_branch"]
        self.run_data["head_branch"] = "stagging"
        with self.assertRaises(ValueError):
            poller.poll(False)
        self.run_data["head_branch"] = original
        def reject_ancestor(cmd, **kwargs):
            if "merge-base" in cmd:
                raise subprocess.CalledProcessError(1, cmd)
        self.calls.side_effect = reject_ancestor
        with self.assertRaises(subprocess.CalledProcessError):
            poller.poll(False)
        self.assertFalse(self.releases())

    def test_failed_local_release_requires_new_attempt(self):
        def fail_deploy(cmd, **kwargs):
            if cmd[0] == "sudo":
                raise subprocess.CalledProcessError(1, cmd)
        self.calls.side_effect = fail_deploy
        with self.assertRaises(subprocess.CalledProcessError):
            poller.poll(False)
        with self.assertRaises(ValueError):
            poller.poll(False)
        self.assertEqual(len(self.releases()), 1)
        self.run_data["run_attempt"] += 1
        self.calls.side_effect = None
        poller.poll(False)
        self.assertEqual(len(self.releases()), 2)
