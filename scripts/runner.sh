#!/usr/bin/env bash
# Bootstrap an isolated SSH server and an anonymous Bore TCP tunnel.
set -euo pipefail
umask 077
dir="$RUNNER_TEMP/runraft"
mkdir -p "$dir"
[[ "$SESSION_ID" =~ ^[a-f0-9]{32}$ ]]
[[ "$PUBLIC_KEY" != *$'\n'* && "$PUBLIC_KEY" != *$'\r'* ]]
read -r key_type key_blob _ <<< "$PUBLIC_KEY"
[[ "$key_type" == ssh-ed25519 && "$key_blob" =~ ^[A-Za-z0-9+/]+={0,2}$ ]]
printf '%s %s\n' "$key_type" "$key_blob" > "$dir/authorized_keys"
ssh-keygen -l -f "$dir/authorized_keys" >/dev/null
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
AllowTcpForwarding yes
Subsystem sftp internal-sftp
EOF
sudo install -d -m 0755 /run/sshd
sudo /usr/sbin/sshd -t -f "$dir/sshd_config"
sudo /usr/sbin/sshd -f "$dir/sshd_config" -E "$dir/sshd.log"

version=v0.6.0
curl -fsSL --retry 3 \
  "https://github.com/ekzhang/bore/releases/download/$version/bore-$version-x86_64-unknown-linux-musl.tar.gz" \
  -o "$dir/bore.tar.gz"
tar -xzf "$dir/bore.tar.gz" -C "$dir"
test -x "$dir/bore"
NO_COLOR=1 RUST_LOG=info nohup "$dir/bore" local 22222 --local-host 127.0.0.1 --to bore.pub \
  >"$dir/bore.log" 2>&1 </dev/null &
pid=$!
printf '%s\n' "$pid" > "$dir/bore.pid"
port=""
for ((i=0;i<30;i++)); do
  kill -0 "$pid" || { cat "$dir/bore.log"; exit 1; }
  port=$(sed -nE 's/.*listening at bore\.pub:([0-9]+).*/\1/p' "$dir/bore.log" | head -n1)
  [[ -n "$port" ]] && break
  sleep 1
done
if [[ ! "$port" =~ ^[0-9]+$ ]]; then
  cat "$dir/bore.log"
  echo "Bore endpoint unavailable" >&2
  exit 1
fi
export ENDPOINT_PORT="$port"
python3 - <<'PY'
import json
import os
from pathlib import Path
directory = Path(os.environ["RUNNER_TEMP"]) / "runraft"
key = " ".join((directory / "host_key.pub").read_text().split()[:2])
data = {"session": os.environ["SESSION_ID"], "run_id": os.environ["GITHUB_RUN_ID"],
        "host": "bore.pub", "port": int(os.environ["ENDPOINT_PORT"]),
        "user": "runner", "host_key": key}
(directory / "endpoint.json").write_text(json.dumps(data) + "\n")
print("SSH endpoint:", data["host"], data["port"])
print("Host public key:", key)
PY
