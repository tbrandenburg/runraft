#!/usr/bin/env bash
# Bootstrap an isolated SSH server and Iroh.
set -euo pipefail
umask 077
dir="$RUNNER_TEMP/runraft"
mkdir -p "$dir"
[[ "$SESSION_ID" =~ ^[a-f0-9]{32}$ ]]
[[ "$PUBLIC_KEY" != *$'\n'* && "$PUBLIC_KEY" != *$'\r'* ]]
read -r key_type key_blob _ <<< "$PUBLIC_KEY"
[[ "$key_type" == ssh-ed25519 && "$key_blob" =~ ^[A-Za-z0-9+/]+={0,2}$ ]]
printf 'restrict,pty %s %s\n' "$key_type" "$key_blob" > "$dir/authorized_keys"
printf '%s %s\n' "$key_type" "$key_blob" > "$dir/controller.pub"
ssh-keygen -l -f "$dir/controller.pub" >/dev/null
test "$(id -un)" = runner

if ! test -x /usr/sbin/sshd; then
  sudo apt-get update
  sudo apt-get install -y openssh-server
fi
ssh-keygen -q -t ed25519 -N '' -f "$dir/host_key"
cat > "$dir/sshd_config" <<EOF
Port 22222
ListenAddress 127.0.0.1
HostKey $dir/host_key
PidFile $dir/sshd.pid
AuthorizedKeysFile $dir/authorized_keys
StrictModes yes
AllowUsers runner
PermitRootLogin no
PubkeyAuthentication yes
AuthenticationMethods publickey
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitEmptyPasswords no
UsePAM yes
AllowAgentForwarding no
X11Forwarding no
DisableForwarding yes
AllowTcpForwarding no
AllowStreamLocalForwarding no
PermitTunnel no
PermitUserEnvironment no
LogLevel ERROR
Subsystem sftp internal-sftp
EOF
sudo install -d -m 0755 /run/sshd
sudo /usr/sbin/sshd -t -f "$dir/sshd_config"
sudo /usr/sbin/sshd -f "$dir/sshd_config" -E "$dir/sshd.log"
ssh-keyscan -T 5 -p 22222 -t ed25519 127.0.0.1 > "$dir/local_host_scan" 2>&1 || { echo "Local OpenSSH handshake failed" >&2; exit 1; }
echo "Local OpenSSH handshake verified."

python3 scripts/runraft.py install-iroh "$dir/iroh-ssh"
bash scripts/iroh-start.sh
export ENDPOINT_HOST="$(cat "$dir/iroh.endpoint")"

python3 - <<'PY'
import json
import os
from pathlib import Path
directory = Path(os.environ["RUNNER_TEMP"]) / "runraft"
key = " ".join((directory / "host_key.pub").read_text().split()[:2])
data = {"session": os.environ["SESSION_ID"], "run_id": os.environ["GITHUB_RUN_ID"],
        "attempt": int(os.environ.get("GITHUB_RUN_ATTEMPT", "1")),
        "transport": "iroh", "host": os.environ["ENDPOINT_HOST"],
        "port": 22,
        "user": "runner", "host_key": key}
(directory / "endpoint.json").write_text(json.dumps(data) + "\n")
print("Endpoint metadata prepared.")
PY
