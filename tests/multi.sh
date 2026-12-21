#!/usr/bin/env bash
# Five simultaneous disposable targets for repository integration testing.
set -euo pipefail
trap 'task down ALL=true' EXIT
task up NAME=node COUNT=5 TIMEOUT=12
task status
inventory=$(task inventory)
names=$(printf 'node-%s\n' 1 2 3 4 5)
test "$(ls .runraft/instances)" = "$names"
test "$(jq -r '.all.hosts | keys[]' "$inventory")" = "$names"
for key in session run_id host host_key; do
  test "$(for n in $names; do jq -er ".$key" ".runraft/instances/$n/endpoint.json"; done | sort -u | wc -l)" = 5
done
test "$(cat .runraft/instances/node-*/id_ed25519.pub | sort -u | wc -l)" = 5
test "$(jq -r '.all.hosts[].ansible_control_path' "$inventory" | sort -u | wc -l)" = 5
for n in $names; do test ! -e ".runraft/instances/$n/iroh-ssh"; done
echo "MULTI_IDENTITIES_PASS: five distinct sessions, credentials, pins and sockets; shared transport"
ansible -i "$inventory" all -m ping </dev/null
# Same random marker path on each VM, distinct contents.
marker="/tmp/runraft-multi-$(uuidgen | tr -d -)"
for n in node-{1..5}; do
  task exec NAME="$n" -- sh -c 'test ! -e "$1" && printf %s "$2" > "$1"' sh "$marker" "$n" </dev/null
done
for n in node-{1..5}; do
  test "$(task exec NAME="$n" -- cat "$marker" </dev/null)" = "$n"
done
test "$(jq -r '.all.hosts | keys | join(",")' "$(task inventory NAME=node-2)")" = node-2
before=$(cat .runraft/instances/node-2/session.json)
task up NAME=node-2
test "$(cat .runraft/instances/node-2/session.json)" = "$before"
# No implicit group deletion, no silent scale-down or replacement.
task down
test -d .runraft/instances/node-1
task down NAME=node-1
test ! -e .runraft/instances/node-1
test "$(task exec NAME=node-2 -- cat "$marker" </dev/null)" = node-2
test "$(jq -r '.all.hosts | keys | join(",")' "$(task inventory)")" = node-2,node-3,node-4,node-5
task down ALL=true
test -z "$(ls -A .runraft/instances)"
trap - EXIT
echo "MULTI_PASS: five concurrent VMs, native Ansible, independent state, safe reuse and selected/bulk cleanup"
