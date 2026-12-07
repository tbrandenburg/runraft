#!/usr/bin/env bash
# Research harness only. All secrets are ephemeral and stay on their generating runner.
set -euo pipefail
umask 077
dir="$RUNNER_TEMP/runraft-iroh"
mkdir -p "$dir"
attempt="$GITHUB_RUN_ATTEMPT"
version=0.2.12
digest=6e39a6b22f14d683598600350ca642d3b67fd0b0a2f2a7b29928ad6cdf032826

install_iroh() {
  test "$(uname -m)" = x86_64
  curl -fsSL --retry 2 --max-time 60 \
    "https://github.com/rustonbsd/iroh-ssh/releases/download/$version/iroh-ssh.linux" \
    -o "$dir/iroh-ssh"
  printf '%s  %s\n' "$digest" "$dir/iroh-ssh" | sha256sum -c -
  chmod 700 "$dir/iroh-ssh"
  "$dir/iroh-ssh" version
}

wait_artifact() {
  local name="$1" destination="$2" max_wait="$3"
  local deadline=$((SECONDS + max_wait))
  mkdir -p "$destination"
  while (( SECONDS < deadline )); do
    if gh run download "$GITHUB_RUN_ID" -R "$GITHUB_REPOSITORY" -n "$name-$attempt" \
         -D "$destination" 2>"$dir/download.err"; then
      echo "Downloaded $name-$attempt"
      return 0
    fi
    sleep 3
  done
  cat "$dir/download.err" >&2
  echo "Timed out waiting for $name-$attempt" >&2
  return 1
}

start_target() {
  # Input is only a controller public key; never import a private key.
  local key_type key_blob
  read -r key_type key_blob _ < "$dir/controller/id_ed25519.pub"
  [[ "$key_type" == ssh-ed25519 && "$key_blob" =~ ^[A-Za-z0-9+/]+={0,2}$ ]]
  printf '%s %s\n' "$key_type" "$key_blob" > "$dir/authorized_keys"
  ssh-keygen -l -f "$dir/authorized_keys" >/dev/null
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
  ssh-keyscan -T 5 -p 22222 -t ed25519 127.0.0.1 >/dev/null
  echo "Local OpenSSH handshake passed"
  RUST_LOG=info nohup "$dir/iroh-ssh" server --ssh-port 22222 \
    >"$dir/iroh.log" 2>&1 </dev/null &
  local pid=$!
  printf '%s\n' "$pid" > "$dir/iroh.pid"
  local endpoint=""
  for ((i=0;i<60;i++)); do
    kill -0 "$pid" 2>/dev/null || { cat "$dir/iroh.log"; return 1; }
    endpoint=$(sed -nE 's/.*iroh-ssh runner@([a-f0-9]{64}).*/\1/p' "$dir/iroh.log" | head -n1)
    [[ -n "$endpoint" ]] && break
    sleep 1
  done
  cat "$dir/iroh.log"
  [[ "$endpoint" =~ ^[a-f0-9]{64}$ ]]
  mkdir -p "$dir/endpoint"
  printf '%s\n' "$endpoint" > "$dir/endpoint/endpoint-id"
  cut -d' ' -f1,2 "$dir/host_key.pub" > "$dir/endpoint/host_key.pub"
  cat /etc/machine-id > "$dir/endpoint/machine-id"
  echo "Iroh endpoint created; not yet evidence of reachability"
}

test_controller() {
  local endpoint
  endpoint=$(cat "$dir/target/endpoint-id")
  [[ "$endpoint" =~ ^[a-f0-9]{64}$ ]]
  [[ "$(cat /etc/machine-id)" != "$(cat "$dir/target/machine-id")" ]]
  printf 'runraft-iroh %s\n' "$(cat "$dir/target/host_key.pub")" > "$dir/known_hosts"
  cat > "$dir/ssh_config" <<EOF
Host runraft-iroh
  HostName $endpoint
  User runner
  ProxyCommand $dir/iroh-ssh proxy %h
  HostKeyAlias runraft-iroh
  HostKeyAlgorithms ssh-ed25519
  UserKnownHostsFile $dir/known_hosts
  GlobalKnownHostsFile /dev/null
  StrictHostKeyChecking yes
  BatchMode yes
  PasswordAuthentication no
  IdentitiesOnly yes
  IdentityFile $dir/id_ed25519
  ConnectTimeout 25
  ServerAliveInterval 10
  ServerAliveCountMax 3
EOF
  local connected=false
  for ((i=0;i<3;i++)); do
    if timeout 35s ssh -v -F "$dir/ssh_config" runraft-iroh 'test "$(id -un)" = runner && test "$(sudo -n id -u)" = 0 && python3 --version'; then
      connected=true
      break
    fi
    sleep 3
  done
  [[ "$connected" == true ]]
  test "$(ssh -F "$dir/ssh_config" runraft-iroh cat /etc/machine-id)" = "$(cat "$dir/target/machine-id")"
  printf 'runraft-iroh-round-trip\n' > "$dir/payload"
  timeout 35s scp -F "$dir/ssh_config" "$dir/payload" runraft-iroh:/tmp/runraft-iroh-test
  timeout 35s scp -F "$dir/ssh_config" runraft-iroh:/tmp/runraft-iroh-test "$dir/returned"
  cmp "$dir/payload" "$dir/returned"
  python3 -m venv "$dir/venv"
  "$dir/venv/bin/pip" -q install 'ansible-core~=2.19.0'
  timeout 45s "$dir/venv/bin/ansible" all -i 'runraft-iroh,' -u runner -b \
    --ssh-common-args="-F $dir/ssh_config -o ControlMaster=no -o ControlPath=none" -m ping
  echo "IROH_E2E_PASS: distinct target, SSH auth, sudo, SCP/SFTP, Ansible ping"
}

case "$1" in
  install) install_iroh ;;
  key) ssh-keygen -q -t ed25519 -N '' -f "$dir/id_ed25519" ;;
  wait-key) wait_artifact iroh-controller-key "$dir/controller" 150 ;;
  start) start_target ;;
  wait-endpoint) wait_artifact iroh-target-endpoint "$dir/target" 200 ;;
  test) test_controller ;;
  done) printf 'controller finished\n' > "$dir/done" ;;
  wait-done) wait_artifact iroh-controller-done "$dir/finish" 240 ;;
  *) exit 2 ;;
esac
