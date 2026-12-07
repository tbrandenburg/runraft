import importlib.util
import hashlib
import io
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
        self.endpoint = {"session": self.session["id"], "run_id": "123", "host": "bore.pub",
                         "user": "runner", "port": 12345, "host_key": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample"}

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
            self.assertIn("Port 12345", config)
            self.assertIn(self.endpoint["host_key"], (path / "known_hosts").read_text())
            host = json.loads((path / "inventory.json").read_text())["all"]["hosts"]["runraft"]
            self.assertTrue(host["ansible_become"])
            self.assertEqual(host["ansible_host"], "runraft")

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
                    rr.pin_endpoint(dict(self.endpoint, port=12346), self.session)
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
            rr.validate_metadata(endpoint, dict(self.session, transport="bore"))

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

    def test_serveo_configuration(self):
        relay_key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAA"
        endpoint = dict(self.endpoint, transport="serveo", host="runraft-" + self.session["id"],
                        port=22, relay_key=relay_key, relay_port=443)
        with self.assertRaises(RuntimeError):
            rr.validate_metadata(endpoint, self.session)
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)
            with patch.object(rr, "STATE", path), patch.object(rr, "SERVEO_FINGERPRINT", rr.relay_fingerprint(relay_key)):
                rr.configure(endpoint, self.session)
            config = (path / "ssh_config").read_text()
            self.assertIn("ProxyJump runraft-relay", config)
            self.assertIn("Port 443", config)
            self.assertIn("[serveo.net]:443 " + relay_key, (path / "relay_known_hosts").read_text())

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
