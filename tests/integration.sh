#!/usr/bin/env bash
# One complete, bounded lifecycle test. Called only against disposable targets.
set -euo pipefail

# Assert rather than silently repair shared descriptors. This identifies the
# first stage that corrupts the controller's standard streams.
check_fds() {
  local fd flags
  for fd in 0 1 2; do
    flags=$(awk '/^flags:/ {print $2}' "/proc/$$/fdinfo/$fd")
    echo "FD_CHECK $1: fd $fd flags $flags"
    (( (8#$flags & 8#4000) == 0 )) || { echo "Unexpected nonblocking controller stream" >&2; exit 1; }
  done
}
# These test commands never consume input. Do not expose the parent shell's
# stdin to SSH, especially when deliberately interrupting the connection.
remote() {
  ssh -n "$@" </dev/null
}
check_fds initial
task up TIMEOUT=8
task status
task exec -- true </dev/null
task exec -- uname -a </dev/null
# Cloud images may share /etc/machine-id. Verify independent writable state
# using a controller-created random marker and a target-created random marker.
scratch=$(mktemp -d)
marker="/tmp/runraft-isolation-$(uuidgen | tr -d -)"
trap 'rm -rf "$scratch"; rm -f "$marker.controller"' EXIT
printf 'controller\n' > "$marker.controller"
remote -F .runraft/instances/runraft/ssh_config runraft "test ! -e '$marker.controller' && printf 'target\\n' > '$marker.target'"
test ! -e "$marker.target"
test "$(remote -F .runraft/instances/runraft/ssh_config runraft cat "$marker.target")" = target
echo "Verified independent controller and target filesystems"
test "$(remote -F .runraft/instances/runraft/ssh_config runraft sudo -n id -u)" = 0
ansible -i "$(task inventory)" all -m ping </dev/null
ansible -i "$(task inventory)" all -m command -a 'id -u' </dev/null
session_before=$(cat .runraft/instances/runraft/session.json)
task up TIMEOUT=8
test "$(cat .runraft/instances/runraft/session.json)" = "$session_before"
test "$(remote -F .runraft/instances/runraft/ssh_config runraft cat "$marker.target")" = target
echo "REUSE_PASS: repeated up kept the same VM and session"
test "$(task exec -- printf '%s' 'hello world' </dev/null)" = 'hello world'
test "$(task exec -- printf '%s' '$(not-a-command)' </dev/null)" = '$(not-a-command)'
echo "ARGUMENTS_PASS: spaces and shell metacharacters preserved"
# Public exec still supports stdin; do not globally set StdinNull.
test "$(printf 'pipe input' | task exec -- cat)" = 'pipe input'
check_fds before-security-tests
ansible -i "$(task inventory)" all -m ping </dev/null
# Exercise the actual multiplexed connection rather than only testing the config.
socket="$HOME/.runraft-cp/runraft-$(jq -er .id .runraft/instances/runraft/session.json)"
test -S "$socket" || { echo "Ansible control socket not found: $socket" >&2; exit 1; }
echo "MULTIPLEX_PASS: session-specific SSH master exists"

# Negative controls: use an otherwise identical config but a wrong key.
check_fds before-negative-auth
ssh-keygen -q -t ed25519 -N '' -f "$scratch/wrong"
config=.runraft/instances/runraft/ssh_config
sed "s|^  IdentityFile .*|  IdentityFile $scratch/wrong|" "$config" > "$scratch/bad_identity_config"
alias=$(awk '/^  HostKeyAlias /{print $2}' "$config")
echo "$alias $(cut -d' ' -f1,2 "$scratch/wrong.pub")" > "$scratch/bad_known_hosts"
sed "s|^  UserKnownHostsFile .*|  UserKnownHostsFile $scratch/bad_known_hosts|" "$config" > "$scratch/bad_host_config"
if timeout 40s ssh -n -F "$scratch/bad_identity_config" runraft true </dev/null >"$scratch/auth.log" 2>&1; then
  echo "Unauthorized SSH key accepted"; exit 1
fi
grep -qi 'Permission denied (publickey)' "$scratch/auth.log"
check_fds after-wrong-key
if timeout 40s ssh -n -F "$scratch/bad_host_config" runraft true </dev/null >"$scratch/host.log" 2>&1; then
  echo "Incorrect host key accepted"; exit 1
fi
grep -Eqi 'REMOTE HOST IDENTIFICATION HAS CHANGED|Host key verification failed' "$scratch/host.log"
check_fds after-wrong-host-key
echo "Wrong key and wrong host key both rejected"

# A real TTY is still allowed, but forwarding is not.
timeout 35s ssh -n -tt -F .runraft/instances/runraft/ssh_config runraft 'test -t 0' </dev/null >"$scratch/tty.log" 2>&1
check_fds after-tty
if timeout 35s ssh -n -F .runraft/instances/runraft/ssh_config -o ExitOnForwardFailure=yes -N \
    -R 127.0.0.1:0:127.0.0.1:22 runraft </dev/null >"$scratch/forward.log" 2>&1; then
  echo "Unexpected remote forwarding success"; exit 1
fi
grep -qi 'remote port forwarding failed' "$scratch/forward.log"
check_fds after-remote-forwarding
# Direct-tcpip is the channel behind local and dynamic forwarding.
if timeout 35s ssh -n -F .runraft/instances/runraft/ssh_config -W 127.0.0.1:22222 runraft \
    </dev/null >"$scratch/direct.log" 2>&1; then
  echo "Unexpected direct forwarding success"; exit 1
fi
grep -qi 'administratively prohibited' "$scratch/direct.log"
check_fds after-direct-forwarding
echo "FORWARDING_PASS: PTY works; remote and direct forwarding denied"
check_fds after-forwarding

# Fail closed when local session files are exposed.
chmod 644 .runraft/instances/runraft/ssh_config
if task inventory >"$scratch/mode.log" 2>&1; then
  echo "Unsafe state unexpectedly accepted"; exit 1
fi
grep -q 'Unsafe local permissions' "$scratch/mode.log"
chmod 600 .runraft/instances/runraft/ssh_config
task inventory >/dev/null
echo "PERMISSIONS_PASS: private state enforced"

# Exercise session resume without replacing the original pin.
rm .runraft/instances/runraft/ready
task up
task exec -- true </dev/null

# 1 MiB of noncompressible content, in both directions.
dd if=/dev/urandom of="$scratch/payload" bs=1024 count=1024 status=none
timeout 60s scp -F .runraft/instances/runraft/ssh_config "$scratch/payload" runraft:/tmp/runraft-sftp-test </dev/null >"$scratch/scp-out.log" 2>&1
check_fds after-scp-upload
timeout 60s scp -F .runraft/instances/runraft/ssh_config runraft:/tmp/runraft-sftp-test "$scratch/returned" </dev/null >"$scratch/scp-in.log" 2>&1
check_fds after-scp-download
cmp "$scratch/payload" "$scratch/returned"
remote -F .runraft/instances/runraft/ssh_config runraft rm -f /tmp/runraft-sftp-test

# Fault injection on our own disposable VM. Preserve identity and SSH host key.
if [[ "${TEST_RECOVERY:-1}" == 1 ]]; then
  cp .runraft/instances/runraft/endpoint.json "$scratch/endpoint.json"
  old_pid=$(remote -F .runraft/instances/runraft/ssh_config runraft 'cat "$HOME/work/_temp/runraft/tunnel.pid"')
  [[ "$old_pid" =~ ^[0-9]+$ ]]
  # SSH may be disconnected by the intentional transport failure.
  check_fds before-fault
  set +e
  timeout 40s ssh -n -F .runraft/instances/runraft/ssh_config runraft "kill -TERM $old_pid" \
      </dev/null >"$scratch/fault.log" 2>&1
  rc=$?
  set -e
  [[ "$rc" == 0 || "$rc" == 255 || "$rc" == 124 ]]
  echo "Fault injection exit: $rc"
  check_fds after-fault
  recovered=false
  for ((i=0;i<10;i++)); do
    if new_pid=$(timeout 35s ssh -n -F .runraft/instances/runraft/ssh_config runraft 'cat "$HOME/work/_temp/runraft/tunnel.pid"' </dev/null 2>"$scratch/reconnect.log"); then
      if [[ "$new_pid" =~ ^[0-9]+$ && "$new_pid" != "$old_pid" ]]; then
        recovered=true
        break
      fi
    fi
    sleep 3
  done
  [[ "$recovered" == true ]]
  check_fds after-reconnect
  test "$(remote -F .runraft/instances/runraft/ssh_config runraft cat "$marker.target")" = target
  task up
  cmp "$scratch/endpoint.json" .runraft/instances/runraft/endpoint.json
  check_fds before-ansible-after-recovery
  ansible -i "$(task inventory)" all -m ping </dev/null
  check_fds after-ansible-recovery
  echo "RECOVERY_PASS: same VM, endpoint and SSH host key; Iroh PID changed"
fi
remote -F .runraft/instances/runraft/ssh_config runraft rm -f "$marker.target"
task down
test ! -e .runraft/instances/runraft
task down
task status
check_fds final
echo "LIFECYCLE_PASS"
