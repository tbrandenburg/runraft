#!/usr/bin/env bash
# One complete, bounded lifecycle test. Called only against disposable targets.
set -euo pipefail
task up TIMEOUT=8
task status
task health
task exec -- uname -a
controller_id=$(cat /etc/machine-id)
target_id=$(ssh -F .runraft/ssh_config runraft cat /etc/machine-id)
test -n "$target_id"
test "$controller_id" != "$target_id"
echo "Verified distinct controller and target machines"
test "$(ssh -F .runraft/ssh_config runraft sudo -n id -u)" = 0
task ansible -- -m ping
task ansible -- -m command -a 'id -u'
session_before=$(cat .runraft/session.json)
task up TIMEOUT=8
test "$(cat .runraft/session.json)" = "$session_before"
test "$(ssh -F .runraft/ssh_config runraft cat /etc/machine-id)" = "$target_id"
echo "REUSE_PASS: repeated up kept the same VM and session"
test "$(task exec -- printf '%s' 'hello world')" = 'hello world'
test "$(task exec -- printf '%s' '$(not-a-command)')" = '$(not-a-command)'
echo "ARGUMENTS_PASS: spaces and shell metacharacters preserved"
ansible -i "$(task inventory)" all -m ping

# Negative controls: use an otherwise identical config but a wrong key.
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
ssh-keygen -q -t ed25519 -N '' -f "$scratch/wrong"
python3 - "$scratch" <<'PY'
from pathlib import Path
import sys
scratch = Path(sys.argv[1])
config = Path(".runraft/ssh_config").read_text().splitlines()
(scratch / "bad_identity_config").write_text("\n".join(
    "  IdentityFile " + str(scratch / "wrong") if line.startswith("  IdentityFile ") else line
    for line in config) + "\n")
alias = next(line.split()[-1] for line in config if line.startswith("  HostKeyAlias "))
key = " ".join((scratch / "wrong.pub").read_text().split()[:2])
(scratch / "bad_known_hosts").write_text(alias + " " + key + "\n")
(scratch / "bad_host_config").write_text("\n".join(
    "  UserKnownHostsFile " + str(scratch / "bad_known_hosts") if line.startswith("  UserKnownHostsFile ") else line
    for line in config) + "\n")
PY
if timeout 40s ssh -F "$scratch/bad_identity_config" runraft true >"$scratch/auth.log" 2>&1; then
  echo "Unauthorized SSH key accepted"; exit 1
fi
grep -i 'Permission denied (publickey)' "$scratch/auth.log"
if timeout 40s ssh -F "$scratch/bad_host_config" runraft true >"$scratch/host.log" 2>&1; then
  echo "Incorrect host key accepted"; exit 1
fi
grep -Ei 'REMOTE HOST IDENTIFICATION HAS CHANGED|Host key verification failed' "$scratch/host.log"
echo "Wrong key and wrong host key both rejected"

# Exercise session resume without replacing the original pin.
rm .runraft/ready
task up
task health

# 1 MiB of noncompressible content, in both directions.
dd if=/dev/urandom of="$scratch/payload" bs=1024 count=1024 status=none
timeout 60s scp -F .runraft/ssh_config "$scratch/payload" runraft:/tmp/runraft-sftp-test
timeout 60s scp -F .runraft/ssh_config runraft:/tmp/runraft-sftp-test "$scratch/returned"
cmp "$scratch/payload" "$scratch/returned"
ssh -F .runraft/ssh_config runraft rm -f /tmp/runraft-sftp-test

# Fault injection on our own disposable VM. Preserve identity and SSH host key.
if [[ "${TEST_RECOVERY:-1}" == 1 ]]; then
  cp .runraft/endpoint.json "$scratch/endpoint.json"
  old_pid=$(ssh -F .runraft/ssh_config runraft 'cat "$HOME/work/_temp/runraft/tunnel.pid"')
  [[ "$old_pid" =~ ^[0-9]+$ ]]
  # SSH may be disconnected by the intentional transport failure.
  set +e
  timeout 40s ssh -F .runraft/ssh_config runraft "kill -TERM $old_pid"
  rc=$?
  set -e
  [[ "$rc" == 0 || "$rc" == 255 || "$rc" == 124 ]]
  recovered=false
  for ((i=0;i<10;i++)); do
    if new_pid=$(timeout 35s ssh -F .runraft/ssh_config runraft 'cat "$HOME/work/_temp/runraft/tunnel.pid"'); then
      if [[ "$new_pid" =~ ^[0-9]+$ && "$new_pid" != "$old_pid" ]]; then
        recovered=true
        break
      fi
    fi
    sleep 3
  done
  [[ "$recovered" == true ]]
  test "$(ssh -F .runraft/ssh_config runraft cat /etc/machine-id)" = "$target_id"
  task up
  cmp "$scratch/endpoint.json" .runraft/endpoint.json
  task ansible -- -m ping
  echo "RECOVERY_PASS: same VM, endpoint and SSH host key; Iroh PID changed"
fi
task down
test ! -e .runraft
task down
task status
echo "LIFECYCLE_PASS"
