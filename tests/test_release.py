import json
from pathlib import Path
import sys
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import release


class ReleaseTests(unittest.TestCase):
    def test_initial_version(self):
        self.assertEqual(release.next_version([], "minor"), "v0.1.0")
        self.assertEqual(release.next_version([], "patch"), "v0.0.1")
        self.assertEqual(release.next_version([], "major"), "v1.0.0")

    def test_bump(self):
        tags = ["v0.9.9", "v0.10.2", "v1.0.0-rc.1", "nightly"]
        self.assertEqual(release.next_version(tags, "patch"), "v0.10.3")
        self.assertEqual(release.next_version(tags, "minor"), "v0.11.0")
        self.assertEqual(release.next_version(tags, "major"), "v1.0.0")
        with self.assertRaises(ValueError):
            release.next_version(tags, "invalid")

    def test_green_gates(self):
        sha = "a" * 40
        row = dict(headSha=sha, status="completed", conclusion="success",
                   url="https://github.com/example/example/actions/runs/1", displayTitle="Endurance 15 minutes")
        with patch.object(release.runraft, "gh_read", return_value=json.dumps([row])) as gh:
            release.check_gates("example/example", "main", sha)
            self.assertEqual(gh.call_count, 3)

    def test_gate_refuses_stale_or_failed_or_missing(self):
        sha = "a" * 40
        row = dict(headSha=sha, status="completed", conclusion="success", url="example")
        for rows in ([], [dict(row, headSha="b" * 40)],
                     [dict(row, status="in_progress")], [dict(row, conclusion="failure")]):
            with self.subTest(rows=rows), patch.object(
                    release.runraft, "gh_read", return_value=json.dumps(rows)):
                with self.assertRaises(RuntimeError):
                    release.check_gates("example/example", "main", sha)

    def test_short_endurance_does_not_pass_release_gate(self):
        sha = "a" * 40
        row = dict(headSha=sha, status="completed", conclusion="success",
                   url="example", displayTitle="Endurance 1 minutes")
        with patch.object(release.runraft, "gh_read", return_value=json.dumps([row])):
            with self.assertRaises(RuntimeError):
                release.check_gates("example/example", "main", sha)

    def test_dirty_checkout_cannot_publish(self):
        with patch.object(release.runraft, "run", return_value=" M README.md"), \
             patch.object(release.runraft, "gh") as gh:
            with self.assertRaises(RuntimeError):
                release.release("minor")
            gh.assert_not_called()


if __name__ == "__main__":
    unittest.main()
