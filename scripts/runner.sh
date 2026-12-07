#!/usr/bin/env bash
# Bootstrap an isolated SSH server and the selected transport.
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
ssh-keyscan -T 5 -p 22222 -t ed25519 127.0.0.1 > "$dir/local_host_scan" 2>&1 || { cat "$dir/local_host_scan"; sudo cat "$dir/sshd.log"; exit 1; }
echo "Local OpenSSH handshake verified."

start_iroh() {
  local pid endpoint=""
  python3 scripts/runraft.py install-iroh "$dir/iroh-ssh" || return 1
  RUST_LOG=info nohup "$dir/iroh-ssh" server --ssh-port 22222 \
    >"$dir/iroh.log" 2>&1 </dev/null &
  pid=$!
  for ((i=0;i<60;i++)); do
    if ! kill -0 "$pid" 2>/dev/null; then
      cat "$dir/iroh.log"
      return 1
    fi
    endpoint=$(sed -nE 's/.*iroh-ssh runner@([a-f0-9]{64}).*/\1/p' "$dir/iroh.log" | head -n1)
    if [[ "$endpoint" =~ ^[a-f0-9]{64}$ ]]; then
      printf '%s\n' "$pid" > "$dir/tunnel.pid"
      export TRANSPORT=iroh ENDPOINT_HOST="$endpoint" ENDPOINT_PORT=22
      return 0
    fi
    sleep 1
  done
  kill "$pid" 2>/dev/null || true
  cat "$dir/iroh.log"
  return 1
}

start_bore() {
  local version=v0.6.0 pid port
  curl -fsSL --retry 1 --max-time 25 \
    "https://github.com/ekzhang/bore/releases/download/$version/bore-$version-x86_64-unknown-linux-musl.tar.gz" \
    -o "$dir/bore.tar.gz" || return 1
  tar -xzf "$dir/bore.tar.gz" -C "$dir" || return 1
  test -x "$dir/bore" || return 1
  NO_COLOR=1 RUST_LOG=info nohup "$dir/bore" local 22222 --local-host 127.0.0.1 --to bore.pub \
    >"$dir/bore.log" 2>&1 </dev/null &
  pid=$!
  for ((i=0;i<15;i++)); do
    if ! kill -0 "$pid" 2>/dev/null; then
      cat "$dir/bore.log"
      return 1
    fi
    port=$(sed -nE 's/.*listening at bore\.pub:([0-9]+).*/\1/p' "$dir/bore.log" | head -n1)
    if [[ "$port" =~ ^[0-9]+$ ]]; then
      printf '%s\n' "$pid" > "$dir/tunnel.pid"
      export TRANSPORT=bore ENDPOINT_HOST=bore.pub ENDPOINT_PORT="$port"
      return 0
    fi
    sleep 1
  done
  kill "$pid" 2>/dev/null || true
  cat "$dir/bore.log"
  return 1
}

start_serveo() {
  local key actual control_output pid relay_port="$1"
  local expected='SHA256:GnmVK+70U6GqbupoV+gg7LnHHUsW1IjrK0cLqvDJxIk'
  echo "Checking Serveo SSH on port $relay_port"
  if ! ssh-keyscan -T 10 -p "$relay_port" -t ed25519 serveo.net > "$dir/relay_scan" 2> "$dir/relay_scan.err"; then
    cat "$dir/relay_scan.err" >&2
    echo "Serveo SSH handshake failed on port $relay_port" >&2
    return 1
  fi
  key=$(awk '$2=="ssh-ed25519" && !found++ {print $2, $3}' "$dir/relay_scan")
  [[ -n "$key" ]] || { echo "Could not obtain Serveo host key" >&2; return 1; }
  printf '%s\n' "$key" > "$dir/relay.pub"
  if [[ "$relay_port" == 22 ]]; then
    printf 'serveo.net %s\n' "$key" > "$dir/relay_known_hosts"
  else
    printf '[serveo.net]:%s %s\n' "$relay_port" "$key" > "$dir/relay_known_hosts"
  fi
  actual=$(ssh-keygen -lf "$dir/relay.pub" | awk 'NR==1 {print $2}') || return 1
  [[ "$actual" == "$expected" ]] || { echo "Serveo host key fingerprint mismatch" >&2; return 1; }
  local alias="runraft-$SESSION_ID"
  local socket="$dir/serveo.sock"
  local -a opts=(-F /dev/null -p "$relay_port" -l runraft -o BatchMode=yes
    -o PreferredAuthentications=none -o PubkeyAuthentication=no
    -o IdentityAgent=none -o StrictHostKeyChecking=yes
    -o GlobalKnownHostsFile=/dev/null -o "UserKnownHostsFile=$dir/relay_known_hosts"
    -o HostKeyAlgorithms=ssh-ed25519 -o ConnectTimeout=10)
  ssh "${opts[@]}" -M -S "$socket" -fNT \
    -o ExitOnForwardFailure=yes -o ServerAliveInterval=20 -o ServerAliveCountMax=3 \
    -R "$alias:22:127.0.0.1:22222" serveo.net || return 1
  control_output=$(ssh "${opts[@]}" -S "$socket" -O check serveo.net 2>&1) || return 1
  pid=$(sed -nE 's/.*pid=([0-9]+).*/\1/p' <<< "$control_output")
  [[ "$pid" =~ ^[0-9]+$ ]] || return 1
  printf '%s\n' "$pid" > "$dir/tunnel.pid"
  export TRANSPORT=serveo ENDPOINT_HOST="$alias" ENDPOINT_PORT=22 RELAY_KEY="$key" RELAY_PORT="$relay_port"
}

case "${REQUESTED_TRANSPORT:-iroh}" in
  iroh) start_iroh || { echo "Iroh transport unavailable" >&2; exit 1; } ;;
  bore) start_bore || { echo "Bore transport unavailable" >&2; exit 1; } ;;
  serveo) start_serveo 443 || start_serveo 22 || { echo "Serveo transport unavailable" >&2; exit 1; } ;;
  *) echo "Unsupported transport" >&2; exit 1 ;;
esac

python3 - <<'PY'
import json
import os
from pathlib import Path
directory = Path(os.environ["RUNNER_TEMP"]) / "runraft"
key = " ".join((directory / "host_key.pub").read_text().split()[:2])
data = {"session": os.environ["SESSION_ID"], "run_id": os.environ["GITHUB_RUN_ID"],
        "transport": os.environ["TRANSPORT"], "host": os.environ["ENDPOINT_HOST"],
        "port": int(os.environ["ENDPOINT_PORT"]),
        "user": "runner", "host_key": key}
if data["transport"] == "serveo":
    data["relay_key"] = os.environ["RELAY_KEY"]
    data["relay_port"] = int(os.environ["RELAY_PORT"])
(directory / "endpoint.json").write_text(json.dumps(data) + "\n")
print("SSH endpoint:", data["transport"], data["host"], data["port"])
print("Host public key:", key)
PY
