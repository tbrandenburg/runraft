import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import instances as mgr


class InstanceTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name) / ".runraft"
        self.patcher = patch.object(mgr, "BASE", self.root)
        self.patcher.start()
        self.addCleanup(self.patcher.stop)
        self.mode = os.umask(0o077)
        self.addCleanup(os.umask, self.mode)

    def test_names_and_count(self):
        self.assertEqual(mgr.requested_names("", 1), ["runraft"])
        self.assertEqual(mgr.requested_names("db", 1), ["db"])
        self.assertEqual(mgr.requested_names("", 3), ["node-1", "node-2", "node-3"])
        self.assertEqual(mgr.requested_names("worker", 2), ["worker-1", "worker-2"])
        for name in ("../escape", "-flag", "all", "localhost", "ungrouped", "A", "a" * 33, "a b"):
            with self.subTest(name=name), self.assertRaises(ValueError):
                mgr.requested_names(name, 1)
        for count in (0, 6):
            with self.assertRaises(ValueError):
                mgr.requested_names("", count)

    def make_instance(self, name, ready=True):
        self.root.mkdir(mode=0o700, exist_ok=True)
        (self.root / "instances").mkdir(mode=0o700, exist_ok=True)
        path = mgr.instance_dir(name)
        path.mkdir(mode=0o700)
        if ready:
            (path / "ready").touch(mode=0o600)
            (path / "inventory.json").write_text(json.dumps({"all":{"hosts":{name:{"ansible_host":"runraft"}}}}))
        return path

    def test_combined_and_selected_inventory(self):
        self.make_instance("web")
        self.make_instance("db")
        self.make_instance("pending", ready=False)
        with patch.object(mgr.runraft, "control_directory"):
            path = mgr.inventory(mgr.managed_names())
            self.assertEqual(set(json.loads(path.read_text())["all"]["hosts"]), {"web", "db"})
            self.assertEqual(mgr.inventory(["db"], selected=True), mgr.instance_dir("db") / "inventory.json")
            with self.assertRaises(RuntimeError):
                mgr.inventory(["pending"], selected=True)

    def test_down_requires_explicit_all(self):
        self.make_instance("web")
        self.make_instance("db")
        with patch.object(mgr, "batch", return_value=0) as batch:
            mgr.main(["down"])
            batch.assert_not_called()
            mgr.main(["--name", "db", "down"])
            batch.assert_called_once_with(["db"], "down")
            batch.reset_mock()
            mgr.main(["--all", "true", "down"])
            batch.assert_called_once_with(["db", "web"], "down")
            with self.assertRaises(ValueError):
                mgr.main(["--name", "db", "--all", "true", "down"])

    def test_capacity_includes_existing_state(self):
        for i in range(1, 6):
            self.make_instance(f"node-{i}", ready=False)
        with patch.object(mgr, "batch", return_value=0) as batch, patch.object(mgr, "verify_transport"):
            with self.assertRaises(ValueError):
                mgr.main(["--name", "extra", "up"])
            batch.assert_not_called()
            mgr.main(["--count", "5", "up"])
            batch.assert_called_once_with([f"node-{i}" for i in range(1, 6)], "up", "60")

    def test_partial_batch_keeps_other_results(self):
        with patch.object(mgr, "worker", side_effect=lambda n, c, *a: (n, int(n == "bad"), "")) as worker:
            self.assertEqual(mgr.batch(["ok", "bad"], "up", "60"), 1)
            self.assertEqual(worker.call_count, 2)

    def test_legacy_and_symlink_state_rejected(self):
        self.root.mkdir(mode=0o700)
        (self.root / "session.json").write_text("{}")
        with self.assertRaises(RuntimeError):
            mgr.main(["status"])
        (self.root / "session.json").unlink()
        (self.root / "instances").symlink_to(self.root, target_is_directory=True)
        with self.assertRaises(RuntimeError):
            mgr.main(["status"])

    def test_named_worker_passes_arguments_without_shell(self):
        cmd = mgr.worker_command("web", "exec", "printf", "%s", "$(not-a-command)")
        self.assertEqual(cmd[-6:], ["--instance", "web", "exec", "printf", "%s", "$(not-a-command)"])

    def test_empty_status_does_not_create_state(self):
        self.assertEqual(mgr.main(["status"]), 0)
        self.assertFalse(self.root.exists())


DRIVER = """
import sys
import instances
ack = sys.argv[1]
script = (
    "import os, sys, time\\n"
    "print('progress-marker', file=sys.stderr)\\n"
    "print('stdout-marker')\\n"
    "deadline = time.monotonic() + 30\\n"
    "while not os.path.exists(%r) and time.monotonic() < deadline:\\n"
    "    time.sleep(0.02)\\n"
    "print('finished', file=sys.stderr)\\n"
    "sys.exit(0 if os.path.exists(%r) else 3)\\n" % (ack, ack)
)
instances.worker_command = lambda name, command, *args: [sys.executable, "-c", script]
sys.exit(instances.batch(sys.argv[2:], "ensure", "60"))
"""


class StreamingTests(unittest.TestCase):
    def start(self, ack, *names):
        scripts = Path(__file__).resolve().parents[1] / "scripts"
        return subprocess.Popen([sys.executable, "-c", DRIVER, str(ack), *names], cwd=scripts,
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)

    def test_single_worker_progress_is_visible_before_completion(self):
        with tempfile.TemporaryDirectory() as temp:
            ack = Path(temp) / "ack"
            proc = self.start(ack, "solo")
            self.addCleanup(proc.kill)
            self.assertEqual(proc.stderr.readline(), "progress-marker\n")
            self.assertIsNone(proc.poll())
            self.assertFalse(ack.exists())
            ack.touch()
            out, err = proc.communicate(timeout=30)
            self.assertEqual(proc.returncode, 0)
            self.assertEqual(err, "finished\n")
            self.assertEqual(out.splitlines(), ["ensure: solo", "stdout-marker", "[solo] OK"])

    def test_multiple_workers_keep_captured_grouped_output(self):
        with tempfile.TemporaryDirectory() as temp:
            ack = Path(temp) / "ack"
            ack.touch()
            proc = self.start(ack, "one", "two")
            self.addCleanup(proc.kill)
            out, err = proc.communicate(timeout=30)
            self.assertEqual(proc.returncode, 0)
            self.assertEqual(err, "")
            lines = out.splitlines()
            self.assertEqual(lines[0], "ensure: one, two")
            self.assertEqual(lines.count("progress-marker"), 2)
            self.assertEqual(lines.count("finished"), 2)
            self.assertLess(lines.index("[one] OK"), lines.index("[two] OK"))
            self.assertEqual(lines[1], "[one] OK")


if __name__ == "__main__":
    unittest.main()
