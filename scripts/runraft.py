#!/usr/bin/env python3
"""Small, dependency-free lifecycle helper for the RunRaft Taskfile."""
import argparse
import base64
import hashlib
import json
import os
import platform
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import sys
import time
import urllib.request
import uuid

ROOT = Path(__file__).resolve().parents[1]
STATE = ROOT / ".runraft"
SESSION = STATE / "session.json"
WORKFLOW = "remote.yml"
RELAY = "bore.pub"
TRANSPORTS = ("iroh", "bore", "serveo")
IROH_VERSION = "0.2.12"
IROH_ASSETS = {
    ("Linux", "x86_64"): ("iroh-ssh.linux", "6e39a6b22f14d683598600350ca642d3b67fd0b0a2f2a7b29928ad6cdf032826"),
    ("Linux", "aarch64"): ("iroh-ssh.linux-aarch64", "4eb2855c0e4cdb07662f9a215dc623b8fc0b7837f6014b16ae6d2445187ae4e6"),
    ("Darwin", "arm64"): ("iroh-ssh.macos", "064094cd96d51d1dfedecec37d01138dc521c69739ddc19b66367a7e318bca4a"),
}

SERVEO_FINGERPRINT = "SHA256:GnmVK+70U6GqbupoV+gg7LnHHUsW1IjrK0cLqvDJxIk"


def iroh_asset(system, machine):
    try:
        return IROH_ASSETS[(system, machine)]
    except KeyError:
        raise RuntimeError("No pinned Iroh binary for " + system + "/" + machine +
                           ". Supported controllers: Linux x86_64/aarch64 and Apple Silicon macOS.") from None


def install_iroh(destination):
    asset, digest = iroh_asset(platform.system(), platform.machine())
    destination = Path(destination)
    destination.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    temporary = destination.with_name(destination.name + ".download")
    url = ("https://github.com/rustonbsd/iroh-ssh/releases/download/" +
           IROH_VERSION + "/" + asset)
    try:
        with urllib.request.urlopen(url, timeout=30) as response, temporary.open("wb") as target:
            checksum = hashlib.sha256()
            total = 0
            while True:
                block = response.read(65536)
                if not block:
                    break
                total += len(block)
                if total > 32 * 1024 * 1024:
                    raise RuntimeError("Iroh download exceeds expected size limit.")
                target.write(block)
                checksum.update(block)
        if checksum.hexdigest() != digest:
            raise RuntimeError("Iroh release checksum mismatch; refusing to execute.")
        temporary.chmod(0o700)
        temporary.replace(destination)
        print("Verified Iroh " + IROH_VERSION + " (" + asset + ")", flush=True)
    finally:
        if temporary.exists():
            temporary.unlink()


def relay_fingerprint(key):
    blob = base64.b64decode(key.split()[1], validate=True)
    return "SHA256:" + base64.b64encode(hashlib.sha256(blob).digest()).decode().rstrip("=")


def run(*args, capture=True, **kwargs):
    return subprocess.run(args, check=True, text=True,
                          stdout=subprocess.PIPE if capture else None, **kwargs).stdout


def gh(*args):
    return run("gh", *args).strip()


def read_session():
    if not SESSION.is_file():
        raise RuntimeError("No local session. Run task up first.")
    return json.loads(SESSION.read_text())


def save_session(session):
    temporary = STATE / "session.tmp"
    temporary.write_text(json.dumps(session, indent=2) + "\n")
    temporary.replace(SESSION)


def repo_name():
    origin = run("git", "-C", str(ROOT), "remote", "get-url", "origin").strip()
    match = re.fullmatch(r"(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([\w.-]+/[\w.-]+)", origin)
    if not match:
        raise RuntimeError("origin must point to a github.com repository.")
    return match[1].removesuffix(".git")


def find_run(session):
    if session.get("run_id"):
        return session["run_id"]
    runs = json.loads(gh("run", "list", "-R", session["repo"], "--workflow",
                         WORKFLOW, "--event", "workflow_dispatch", "--limit", "100",
                         "--json", "databaseId,displayTitle"))
    matches = [r["databaseId"] for r in runs
               if r["displayTitle"] == "RunRaft " + session["id"]]
    if len(matches) > 1:
        raise RuntimeError("Multiple matching runs; cancel manually in GitHub Actions.")
    if matches:
        session["run_id"] = matches[0]
        save_session(session)
        return matches[0]
    return None


def view(session):
    return json.loads(gh("run", "view", str(session["run_id"]), "-R",
                         session["repo"], "--json", "status,conclusion,url"))


def validate_metadata(data, session):
    if data.get("session") != session["id"] or str(data.get("run_id")) != str(session["run_id"]):
        raise RuntimeError("Artifact does not match this session/run.")
    transport = data.get("transport", "bore")
    if data.get("user") != "runner":
        raise RuntimeError("Unexpected SSH user.")
    if session.get("transport") and transport != session["transport"]:
        raise RuntimeError("Artifact transport does not match the requested transport.")
    if transport == "iroh":
        if not re.fullmatch(r"[a-f0-9]{64}", data.get("host", "")) or data.get("port") != 22:
            raise RuntimeError("Invalid Iroh endpoint.")
    elif transport == "bore":
        if data.get("host") != RELAY:
            raise RuntimeError("Unexpected Bore endpoint.")
    elif transport == "serveo":
        if data.get("host") != "runraft-" + session["id"] or data.get("port") != 22:
            raise RuntimeError("Unexpected Serveo endpoint.")
        if type(data.get("relay_port")) is not int or data["relay_port"] not in (22, 443):
            raise RuntimeError("Unexpected Serveo relay port.")
        relay_key = data.get("relay_key", "")
        if not re.fullmatch(r"ssh-ed25519 [A-Za-z0-9+/]+={0,2}", relay_key):
            raise RuntimeError("Invalid relay host key.")
        if relay_fingerprint(relay_key) != SERVEO_FINGERPRINT:
            raise RuntimeError("Serveo host key fingerprint mismatch.")
    else:
        raise RuntimeError("Unsupported transport.")
    if type(data.get("port")) is not int or not 1 <= data["port"] <= 65535:
        raise RuntimeError("Invalid SSH port.")
    if not re.fullmatch(r"ssh-ed25519 [A-Za-z0-9+/]+={0,2}", data.get("host_key", "")):
        raise RuntimeError("Invalid SSH host key.")


def ssh_quote(path):
    value = str(path)
    if "\n" in value or "\r" in value:
        raise RuntimeError("Unsupported newline in repository path.")
    return '"' + value.replace("\\", "\\\\").replace('"', '\\"').replace("%", "%%") + '"'


def configure(data, session):
    validate_metadata(data, session)
    alias = "runraft-" + session["id"]
    (STATE / "known_hosts").write_text(alias + " " + data["host_key"] + "\n")
    config = STATE / "ssh_config"
    lines = [
        "Host runraft", "  HostName " + data["host"], "  Port " + str(data["port"]),
        "  User runner", "  HostKeyAlias " + alias,
        "  IdentityFile " + ssh_quote(STATE / "id_ed25519"),
        "  UserKnownHostsFile " + ssh_quote(STATE / "known_hosts"),
        "  GlobalKnownHostsFile /dev/null", "  StrictHostKeyChecking yes",
        "  IdentitiesOnly yes", "  BatchMode yes", "  PasswordAuthentication no",
        "  ConnectTimeout 25", "  ServerAliveInterval 20", "  ServerAliveCountMax 3",
        "  HostKeyAlgorithms ssh-ed25519", ""
    ]
    if data.get("transport") == "iroh":
        proxy = shlex.quote(str(STATE / "iroh-ssh")).replace("%", "%%")
        lines.insert(1, "  ProxyCommand " + proxy + " proxy %h")
    if data.get("transport") == "serveo":
        lines.insert(1, "  ProxyJump runraft-relay")
        relay_port = data["relay_port"]
        relay_name = "serveo.net" if relay_port == 22 else "[serveo.net]:443"
        (STATE / "relay_known_hosts").write_text(relay_name + " " + data["relay_key"] + "\n")
        lines.extend([
            "Host runraft-relay", "  HostName serveo.net", "  Port " + str(relay_port),
            "  User runraft", "  BatchMode yes", "  PreferredAuthentications none",
            "  PubkeyAuthentication no", "  IdentityAgent none",
            "  StrictHostKeyChecking yes", "  GlobalKnownHostsFile /dev/null",
            "  UserKnownHostsFile " + ssh_quote(STATE / "relay_known_hosts"),
            "  HostKeyAlgorithms ssh-ed25519", "  ConnectTimeout 10",
            "  ServerAliveInterval 20", "  ServerAliveCountMax 3", ""
        ])
    config.write_text("\n".join(lines))
    inventory = {"all": {"hosts": {"runraft": {
        "ansible_host": "runraft", "ansible_user": "runner",
        "ansible_connection": "ssh", "ansible_become": True,
        "ansible_ssh_args": "-o ControlMaster=no -o ControlPath=none",
        "ansible_python_interpreter": "/usr/bin/python3",
        "ansible_ssh_common_args": "-F " + shlex.quote(str(config))
    }}}}
    (STATE / "inventory.json").write_text(json.dumps(inventory, indent=2) + "\n")


def wait_ready(session):
    deadline = time.monotonic() + 300
    while time.monotonic() < deadline:
        run_id = find_run(session)
        if run_id:
            info = view(session)
            if info["status"] == "completed":
                raise RuntimeError("Workflow ended: " + str(info["conclusion"]) + " — " + info["url"])
            artifacts = json.loads(gh("api", "repos/" + session["repo"] +
                                      "/actions/runs/" + str(run_id) + "/artifacts"))
            if any(a["name"] == "runraft-" + session["id"] and not a["expired"]
                   for a in artifacts["artifacts"]):
                directory = STATE / "endpoint"
                directory.mkdir(exist_ok=True)
                gh("run", "download", str(run_id), "-R", session["repo"],
                   "-n", "runraft-" + session["id"], "-D", str(directory))
                data = json.loads((directory / "endpoint.json").read_text())
                configure(data, session)
                for _ in range(6):
                    try:
                        probe = subprocess.run(["ssh", "-F", str(STATE / "ssh_config"),
                                                "runraft", "true"], timeout=35)
                    except subprocess.TimeoutExpired:
                        print("SSH probe timed out; retrying", file=sys.stderr)
                        time.sleep(3)
                        continue
                    if probe.returncode == 0:
                        print("Ready:", info["url"])
                        print("Use task ssh, task exec -- uname -a, or task inventory.")
                        return
                    time.sleep(3)
                raise RuntimeError("Endpoint published, but SSH probe failed.")
        time.sleep(4)
    raise RuntimeError("Runner discovery timed out. Use task status or task down.")


def up(minutes, transport="iroh"):
    if transport not in TRANSPORTS:
        raise RuntimeError("Unsupported transport: " + transport)
    if not 5 <= minutes <= 360:
        raise RuntimeError("TIMEOUT must be between 5 and 360 minutes.")
    if STATE.exists():
        raise RuntimeError("Local session exists. Run task status or task down.")
    for name in ("gh", "git", "ssh", "ssh-keygen"):
        if not shutil.which(name):
            raise RuntimeError("Missing prerequisite: " + name)
    repo = repo_name()
    # REST also works with the short-lived GITHUB_TOKEN in a controller job.
    details = json.loads(gh("api", "repos/" + repo))
    permissions = details.get("permissions")
    if permissions is not None and not permissions.get("push"):
        if os.environ.get("GITHUB_ACTIONS") != "true" or os.environ.get("GITHUB_REPOSITORY", "").lower() != repo.lower():
            raise RuntimeError("Fork RunRaft and clone your fork; workflow dispatch requires write access.")
    ref = details["default_branch"]
    # New forks may have workflows disabled by default.
    workflow = json.loads(gh("api", "repos/" + details["full_name"] +
                             "/actions/workflows/" + WORKFLOW))
    if workflow["state"] != "active":
        gh("workflow", "enable", WORKFLOW, "-R", details["full_name"])
    session = {"id": uuid.uuid4().hex, "repo": details["full_name"], "ref": ref,
               "transport": transport}
    STATE.mkdir(mode=0o700)
    try:
        if transport == "iroh":
            install_iroh(STATE / "iroh-ssh")
        run("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "runraft-" + session["id"],
            "-f", str(STATE / "id_ed25519"))
        public_key = (STATE / "id_ed25519.pub").read_text().strip()
        save_session(session)
    except BaseException:
        # No dispatch has happened yet; clean incomplete local state.
        shutil.rmtree(STATE)
        raise
    print("Dispatching", session["repo"], session["id"], flush=True)
    gh("workflow", "run", WORKFLOW, "-R", session["repo"], "--ref", ref,
       "-f", "session=" + session["id"], "-f", "public_key=" + public_key,
       "-f", "minutes=" + str(minutes), "-f", "transport=" + transport)
    wait_ready(session)


def status():
    session = read_session()
    if not find_run(session):
        print("No matching workflow run visible yet:", session["id"])
    else:
        print(json.dumps(view(session), indent=2))


def down():
    session = read_session()
    for _ in range(6):
        if find_run(session):
            break
        time.sleep(3)
    else:
        raise RuntimeError("Run not found. Check Actions before deleting .runraft manually.")
    if view(session)["status"] != "completed":
        gh("run", "cancel", str(session["run_id"]), "-R", session["repo"])
        for _ in range(15):
            if view(session)["status"] == "completed":
                break
            time.sleep(2)
        else:
            raise RuntimeError("Cancellation requested, not yet confirmed. Retry task down.")
    shutil.rmtree(STATE)
    print("Runner stopped; local session removed.")


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("command", choices=["up", "status", "down", "ssh", "exec", "inventory", "install-iroh"])
    parser.add_argument("args", nargs=argparse.REMAINDER)
    ns = parser.parse_args()
    if ns.command == "up":
        up(int(ns.args[0]) if ns.args else 60, ns.args[1] if len(ns.args) > 1 else "iroh")
    elif ns.command == "install-iroh":
        if len(ns.args) != 1:
            raise RuntimeError("install-iroh requires a destination path.")
        install_iroh(ns.args[0])
    elif ns.command == "status":
        status()
    elif ns.command == "down":
        down()
    elif ns.command == "inventory":
        path = STATE / "inventory.json"
        if not path.is_file():
            raise RuntimeError("No ready inventory. Run task up.")
        print(path)
    else:
        config = STATE / "ssh_config"
        if not config.is_file():
            raise RuntimeError("No SSH configuration. Run task up.")
        args = ns.args
        if ns.command == "exec":
            if not args:
                raise RuntimeError("Supply a remote command, e.g. task exec -- uname -a")
            args = [shlex.join(args)]
        os.execvp("ssh", ["ssh", "-F", str(config), "runraft", *args])


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, ValueError, OSError, subprocess.SubprocessError) as exc:
        print("runraft:", exc, file=sys.stderr)
        if SESSION.exists():
            print("Local session retained; check task status / task down.", file=sys.stderr)
        sys.exit(1)
