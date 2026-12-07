import importlib.util
import hashlib
import io
import os
import sys
import json
from pathlib import Path
import tempfile
import subprocess
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("runraft", Path(__file__).resolve().parents[1] / "scripts/runraft.py")
rr = importlib.util.module_from_spec(spec)
spec.loader.exec_module(rr)


class SessionTests(unittest.TestCase):
    def setUp(self):
        self.session = {"id": "a" * 32, "run_id": 123, "repo": "owner/fork"}
        self.endpoint = {"session": self.session["id"], "run_id": "123", "host": "b" * 64, "transport": "iroh",
                         "user": "runner", "port": 22, "host_key": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample"}

    def test_metadata(self):
        rr.validate_metadata(self.endpoint, self.session)

    def test_reject_wrong_endpoint(self):
        for key, value in (("session", "wrong"), ("run_id", "456"), ("host", "bad.example"),
                           ("user", "root"), ("port", 0), ("port", "123"), ("host_key", "ssh-rsa AAA"),
                           ("host_key", "ssh-ed25519 AAA\nextra")):
            with self.subTest(key=key):
                with self.assertRaises(RuntimeError):
                    rr.validate_metadata(dict(self.endpoint, **{key: value}), self.session)

    def test_generate_configuration(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)
            with patch.object(rr, "STATE", path):
                rr.configure(self.endpoint, self.session)
            config = (path / "ssh_config").read_text()
            self.assertIn("StrictHostKeyChecking yes", config)
            self.assertIn("HostKeyAlias runraft-" + self.session["id"], config)
            self.assertIn("Port 22", config)
            self.assertIn(self.endpoint["host_key"], (path / "known_hosts").read_text())
            host = json.loads((path / "inventory.json").read_text())["all"]["hosts"]["runraft"]
            self.assertTrue(host["ansible_become"])
            self.assertEqual(host["ansible_host"], "runraft")
            self.assertIn("ControlMaster=auto", host["ansible_ssh_args"])
            self.assertIn(self.session["id"], host["ansible_control_path"])
            self.assertEqual(host["ansible_ssh_timeout"], 45)
            self.assertEqual(host["ansible_control_path_dir"], str(Path.home() / ".runraft-cp"))

    def test_private_state_audit(self):
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory) / "state"
            state.mkdir(mode=0o700)
            with patch.object(rr, "STATE", state):
                rr.audit_state()
                key = state / "id_ed25519"
                key.write_text("test-only")
                key.chmod(0o600)
                rr.audit_state()
                key.chmod(0o644)
                with self.assertRaises(RuntimeError):
                    rr.audit_state()
                key.unlink()
                key.symlink_to("/dev/null")
                with self.assertRaises(RuntimeError):
                    rr.audit_state()
                key.unlink()
                state.chmod(0o755)
                with self.assertRaises(RuntimeError):
                    rr.audit_state()

    def test_private_control_directory(self):
        with tempfile.TemporaryDirectory() as directory:
            with patch.object(rr.Path, "home", return_value=Path(directory)):
                path = rr.control_directory()
                self.assertEqual(path.stat().st_mode & 0o777, 0o700)
                path.chmod(0o755)
                with self.assertRaises(RuntimeError):
                    rr.control_directory()

    def test_empty_status_and_down_are_safe(self):
        with tempfile.TemporaryDirectory() as directory:
            with patch.object(rr, "STATE", Path(directory) / "missing"):
                with patch.object(rr, "gh") as gh, patch("builtins.print"):
                    rr.status()
                    rr.down()
                    gh.assert_not_called()

    def test_up_reuses_existing_session_without_dispatch(self):
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory)
            session = state / "session.json"
            session.write_text(json.dumps(self.session))
            with patch.object(rr, "STATE", state), patch.object(rr, "SESSION", session):
                with patch.object(rr.shutil, "which", return_value="/usr/bin/example"), patch.object(rr, "wait_ready") as ready, patch.object(rr, "gh") as gh:
                    rr.up(60)
                    ready.assert_called_once_with(self.session)
                    gh.assert_not_called()

    def test_pinned_endpoint_cannot_change(self):
        with tempfile.TemporaryDirectory() as directory:
            with patch.object(rr, "STATE", Path(directory)):
                rr.pin_endpoint(self.endpoint, self.session)
                rr.pin_endpoint(self.endpoint, self.session)
                with self.assertRaises(RuntimeError):
                    rr.pin_endpoint(dict(self.endpoint, host="c" * 64), self.session)
                with self.assertRaises(RuntimeError):
                    rr.pin_endpoint(dict(self.endpoint, host_key="ssh-ed25519 AAA"), self.session)

    def test_replayed_attempt_rejected(self):
        with self.assertRaises(RuntimeError):
            rr.validate_metadata(dict(self.endpoint, attempt=2), self.session)

    def test_read_retry_is_bounded(self):
        error = subprocess.CalledProcessError(1, ["gh"])
        with patch.object(rr, "gh", side_effect=[error, "ok"]) as gh, patch.object(rr.time, "sleep"):
            self.assertEqual(rr.gh_read("api", "test"), "ok")
            self.assertEqual(gh.call_count, 2)
        with patch.object(rr, "gh", side_effect=error) as gh, patch.object(rr.time, "sleep"):
            with self.assertRaises(subprocess.CalledProcessError):
                rr.gh_read("api", "test")
            self.assertEqual(gh.call_count, 3)

    def test_probe_isolates_inherited_descriptors(self):
        # A child can alter O_NONBLOCK on its parent's shared open file
        # description even after it exits. Exercise that mechanism, not a mock
        # assertion about an argument alone.
        read_fd, write_fd = os.pipe()
        try:
            code = "import os; os.set_blocking(0, False); os._exit(255)"
            subprocess.run([sys.executable, "-c", code], stdin=read_fd)
            self.assertFalse(os.get_blocking(read_fd))
            os.set_blocking(read_fd, True)
            real_run = subprocess.run

            def adversarial_ssh(*args, **kwargs):
                self.assertIn("-n", args[0])
                self.assertEqual(kwargs["stdin"], subprocess.DEVNULL)
                self.assertEqual(kwargs["stdout"], subprocess.DEVNULL)
                self.assertEqual(kwargs["stderr"], subprocess.PIPE)
                return real_run([sys.executable, "-c", code], **kwargs)

            # Simulate the caller's fd0 using a private pipe; restore it even
            # on failure. The adversarial child must not mutate it.
            original = os.dup(0)
            try:
                os.dup2(read_fd, 0)
                with patch.object(rr.subprocess, "run", side_effect=adversarial_ssh):
                    self.assertFalse(rr.probe_ssh())
                self.assertTrue(os.get_blocking(0))
            finally:
                os.dup2(original, 0)
                os.close(original)
        finally:
            os.close(read_fd)
            os.close(write_fd)

    def test_probe_timeout_is_retryable(self):
        with patch.object(rr.subprocess, "run", side_effect=subprocess.TimeoutExpired("ssh", 35)):
            self.assertFalse(rr.probe_ssh())

    def test_iroh_configuration(self):
        endpoint = dict(self.endpoint, transport="iroh", host="b" * 64, port=22)
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)
            with patch.object(rr, "STATE", path):
                rr.configure(endpoint, dict(self.session, transport="iroh"))
            config = (path / "ssh_config").read_text()
            self.assertIn("ProxyCommand " + str(path / "iroh-ssh") + " proxy %h", config)
            self.assertIn("StrictHostKeyChecking yes", config)
            self.assertIn("HostName " + "b" * 64, config)
        for host in ("bore.pub", "a" * 63, "a" * 64 + " extra"):
            with self.assertRaises(RuntimeError):
                rr.validate_metadata(dict(endpoint, host=host), self.session)
        with self.assertRaises(RuntimeError):
            rr.validate_metadata(dict(endpoint, transport="bore"), self.session)

    def test_iroh_supported_platforms(self):
        self.assertEqual(rr.iroh_asset("Linux", "x86_64")[0], "iroh-ssh.linux")
        self.assertEqual(rr.iroh_asset("Linux", "aarch64")[0], "iroh-ssh.linux-aarch64")
        self.assertEqual(rr.iroh_asset("Darwin", "arm64")[0], "iroh-ssh.macos")
        with self.assertRaises(RuntimeError):
            rr.iroh_asset("Darwin", "x86_64")

    def test_iroh_download_checksum(self):
        payload = b"example-binary"
        digest = hashlib.sha256(payload).hexdigest()
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "iroh-ssh"
            with patch.object(rr, "iroh_asset", return_value=("example", digest)):
                with patch.object(rr.urllib.request, "urlopen", return_value=io.BytesIO(payload)):
                    rr.install_iroh(path)
            self.assertEqual(path.read_bytes(), payload)
            self.assertEqual(path.stat().st_mode & 0o777, 0o700)
            with patch.object(rr, "iroh_asset", return_value=("example", "0" * 64)):
                with patch.object(rr.urllib.request, "urlopen", return_value=io.BytesIO(b"bad")):
                    with self.assertRaises(RuntimeError):
                        rr.install_iroh(path)
            self.assertEqual(path.read_bytes(), payload)
            self.assertFalse(path.with_name("iroh-ssh.download").exists())

    def test_origin_https_and_ssh(self):
        for origin in ("https://github.com/owner/fork.git", "git@github.com:owner/fork.git"):
            with patch.object(rr, "run", return_value=origin):
                self.assertEqual(rr.repo_name(), "owner/fork")

    def test_find_only_matching_run(self):
        response = json.dumps([{"databaseId": 1, "displayTitle": "unrelated"},
                               {"databaseId": 2, "displayTitle": "RunRaft " + self.session["id"]}])
        session = dict(self.session)
        del session["run_id"]
        with patch.object(rr, "gh", return_value=response), patch.object(rr, "save_session"):
            self.assertEqual(rr.find_run(session), 2)
            self.assertEqual(session["run_id"], 2)


if __name__ == "__main__":
    unittest.main()
