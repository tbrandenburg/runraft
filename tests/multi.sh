#!/usr/bin/env bash
# Five simultaneous disposable targets for repository integration testing.
set -euo pipefail
trap 'task down ALL=true' EXIT
task up NAME=node COUNT=5 TIMEOUT=12
task status
inventory=$(task inventory)
python3 - "$inventory" <<'PY'
import json
from pathlib import Path
import sys
names = [f"node-{i}" for i in range(1, 6)]
root = Path(".runraft/instances")
assert set(p.name for p in root.iterdir()) == set(names)
hosts = json.loads(Path(sys.argv[1]).read_text())["all"]["hosts"]
assert set(hosts) == set(names)
meta = [json.loads((root / n / "endpoint.json").read_text()) for n in names]
for key in ("session", "run_id", "host", "host_key"):
    assert len({m[key] for m in meta}) == 5, key
assert len({(root / n / "id_ed25519.pub").read_text() for n in names}) == 5
assert len({hosts[n]["ansible_control_path"] for n in names}) == 5
assert all(not (root / n / "iroh-ssh").exists() for n in names)
print("MULTI_IDENTITIES_PASS: five distinct sessions, credentials, pins and sockets; shared transport")
PY
ansible -i "$inventory" all -m ping </dev/null
# Same random marker path on each VM, distinct contents.
marker="/tmp/runraft-multi-$(python3 -c 'import uuid; print(uuid.uuid4().hex)')"
for n in node-{1..5}; do
  task exec NAME="$n" -- sh -c 'test ! -e "$1" && printf %s "$2" > "$1"' sh "$marker" "$n" </dev/null
done
for n in node-{1..5}; do
  test "$(task exec NAME="$n" -- cat "$marker" </dev/null)" = "$n"
done
test "$(python3 -c 'import json,sys; print(",".join(json.load(open(sys.argv[1]))["all"]["hosts"]))' "$(task inventory NAME=node-2)")" = node-2
before=$(cat .runraft/instances/node-2/session.json)
task up NAME=node-2
test "$(cat .runraft/instances/node-2/session.json)" = "$before"
# No implicit group deletion, no silent scale-down or replacement.
task down
test -d .runraft/instances/node-1
task down NAME=node-1
test ! -e .runraft/instances/node-1
test "$(task exec NAME=node-2 -- cat "$marker" </dev/null)" = node-2
python3 - "$(task inventory)" <<'PY'
import json
import sys
assert set(json.load(open(sys.argv[1]))["all"]["hosts"]) == {f"node-{i}" for i in range(2, 6)}
PY
task down ALL=true
test -z "$(ls -A .runraft/instances)"
trap - EXIT
echo "MULTI_PASS: five concurrent VMs, native Ansible, independent state, safe reuse and selected/bulk cleanup"
