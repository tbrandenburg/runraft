#!/usr/bin/env python3
"""Project-scoped named sessions; the existing single-session helper is the worker."""
import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
import fcntl
import hashlib
import json
import os
from pathlib import Path
import platform
import subprocess
import sys

import runraft

ROOT = runraft.ROOT
BASE = ROOT / ".runraft"
DEFAULT = "runraft"
MAX_INSTANCES = 5


def requested_names(name, count):
    if not 1 <= count <= MAX_INSTANCES:
        raise ValueError(f"COUNT must be 1..{MAX_INSTANCES}")
    if name:
        runraft.validate_name(name)
    if count == 1:
        return [name or DEFAULT]
    return [runraft.validate_name(f"{name or 'node'}-{i}") for i in range(1, count + 1)]


def instance_dir(name):
    return BASE / "instances" / runraft.validate_name(name)


@contextmanager
def project_lock(create=False):
    """Serialize lifecycle/inventory changes across local Task invocations."""
    if create:
        BASE.mkdir(mode=0o700, exist_ok=True)
    try:
        runraft.require_private(BASE, directory=True)
    except FileNotFoundError:
        yield False
        return
    fd = os.open(BASE, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        fcntl.flock(fd, fcntl.LOCK_EX)
        runraft.require_private(BASE, directory=True)
        for entry in BASE.iterdir():
            if entry.name not in {"instances", "iroh-ssh", "inventory.json", "inventory.tmp", "iroh-ssh.download"}:
                raise RuntimeError("Legacy or unexpected local state. Stop old sessions using the previous version before upgrading; do not delete live session state.")
            runraft.require_private(entry, directory=entry.name == "instances")
        if create:
            (BASE / "instances").mkdir(mode=0o700, exist_ok=True)
        yield True
    finally:
        os.close(fd)


def managed_names():
    directory = BASE / "instances"
    if not directory.exists():
        return []
    runraft.require_private(directory, directory=True)
    names = []
    for path in directory.iterdir():
        runraft.validate_name(path.name)
        runraft.require_private(path, directory=True)
        names.append(path.name)
    return sorted(names)


def verify_transport(install=False):
    binary = BASE / "iroh-ssh"
    if install and not binary.exists():
        runraft.install_iroh(binary)
    runraft.require_private(binary)
    _, expected = runraft.iroh_asset(platform.system(), platform.machine())
    with binary.open("rb") as stream:
        actual = hashlib.sha256(stream.read(32 * 1024 * 1024 + 1)).hexdigest()
    if actual != expected:
        raise RuntimeError("Shared transport checksum mismatch. Stop sessions and investigate before reinstalling.")
    return binary


def worker_command(name, command, *args):
    return [sys.executable, str(ROOT / "scripts/runraft.py"), "--instance",
            runraft.validate_name(name), command, *args]


def stream(name, command, *args):
    """A single worker writes progress straight to our streams as it happens."""
    env = dict(os.environ, PYTHONUNBUFFERED="1")
    result = subprocess.run(worker_command(name, command, *args),
                            stdin=subprocess.DEVNULL, env=env)
    return name, result.returncode, ""


def worker(name, command, *args):
    # Every lifecycle worker has independent descriptors and global state.
    result = subprocess.run(worker_command(name, command, *args),
                            stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, text=True)
    return name, result.returncode, result.stdout


def batch(names, command, *args):
    if not names:
        return 0
    print(f"{command}: {', '.join(names)}", flush=True)
    failed = []
    with ThreadPoolExecutor(max_workers=min(MAX_INSTANCES, len(names))) as pool:
        run_one = stream if len(names) == 1 else worker
        futures = [pool.submit(run_one, name, command, *args) for name in names]
        for future in futures:
            name, code, output = future.result()
            print(f"[{name}] {'OK' if code == 0 else 'FAILED'}", flush=True)
            if output:
                print(output.rstrip(), flush=True)
            if code:
                failed.append(name)
    if failed:
        print("Failed: " + ", ".join(failed) +
              ". Successful instances and unresolved session state are retained.", file=sys.stderr)
    return int(bool(failed))


def inventory(names, selected=False):
    runraft.control_directory()
    hosts = {}
    for name in names:
        path = instance_dir(name)
        for entry in path.iterdir():
            runraft.require_private(entry, directory=entry.is_dir())
        if not (path / "ready").is_file():
            if selected:
                raise RuntimeError(f"{name} has no ready inventory; run task up NAME={name}")
            continue
        source = path / "inventory.json"
        runraft.require_private(source)
        data = json.loads(source.read_text())["all"]["hosts"]
        if set(data) != {name}:
            raise RuntimeError("Inventory name mismatch for " + name)
        hosts.update(data)
    if not hosts:
        raise RuntimeError("No ready instances. Run task up first.")
    if selected:
        return instance_dir(names[0]) / "inventory.json"
    target = BASE / "inventory.json"
    temporary = BASE / "inventory.tmp"
    temporary.write_text(json.dumps({"all": {"hosts": hosts}}, indent=2) + "\n")
    temporary.replace(target)
    return target


def main(argv=None):
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--name", default="")
    parser.add_argument("--count", type=int, default=1)
    parser.add_argument("--timeout", type=int, default=60)
    parser.add_argument("--all", choices=("true", "false"), default="false")
    parser.add_argument("command", choices=("up", "ensure", "ssh", "exec", "inventory", "status", "down"))
    parser.add_argument("args", nargs=argparse.REMAINDER)
    ns = parser.parse_args(argv)
    ensure = ns.command == "ensure"
    if ensure:
        ns.command = "up"
    if ns.name:
        runraft.validate_name(ns.name)
    if ns.all == "true" and (ns.name or ns.command != "down"):
        raise ValueError("ALL=true is only for down, without NAME")
    if ns.command != "exec" and ns.args:
        raise ValueError("Only exec accepts remote command arguments")
    if ns.command != "up" and (ns.count != 1 or ns.timeout != 60):
        raise ValueError("COUNT and TIMEOUT apply only to up")
    if ns.command == "exec" and not ns.args:
        raise ValueError("Supply a remote command, e.g. task exec -- uname -a")
    name = ns.name or DEFAULT
    targets = requested_names(ns.name, ns.count) if ns.command == "up" else []
    if ns.command == "up" and not 5 <= ns.timeout <= 360:
        raise ValueError("TIMEOUT must be between 5 and 360 minutes")
    connect = None
    with project_lock(create=ns.command == "up") as exists:
        names = managed_names() if exists else []
        if ns.command == "up":
            if len(set(names) | set(targets)) > MAX_INSTANCES:
                raise ValueError(f"At most {MAX_INSTANCES} tracked instances per checkout. Stop unused instances first.")
            verify_transport(install=True)
            (BASE / "inventory.json").unlink(missing_ok=True)
            return batch(targets, "ensure" if ensure else "up", str(ns.timeout))
        if ns.command == "down":
            if exists:
                (BASE / "inventory.json").unlink(missing_ok=True)
            selected = names if ns.all == "true" else [name] if name in names else []
            if not selected:
                print("Already stopped.")
                return 0
            return batch(selected, "down")
        if ns.command == "status":
            selected = [name] if ns.name and name in names else names if not ns.name else []
            if not selected:
                print("No managed instances.")
                return 0
            return batch(selected, "status")
        if ns.command == "inventory":
            if ns.name and name not in names:
                raise RuntimeError("Unknown instance: " + name)
            selected = [name] if ns.name else names
            if not selected:
                raise RuntimeError("No ready instances. Run task up first.")
            verify_transport()
            print(inventory(selected, selected=bool(ns.name)))
            return 0
        if name not in names:
            raise RuntimeError("Unknown instance: " + name + ". Run task up NAME=" + name)
        verify_transport()
        connect = worker_command(name, ns.command, *ns.args)
    # Do not keep the lifecycle lock held during an interactive shell.
    os.execv(connect[0], connect)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (RuntimeError, ValueError, OSError, subprocess.SubprocessError) as exc:
        print("runraft:", exc, file=sys.stderr)
        sys.exit(1)
