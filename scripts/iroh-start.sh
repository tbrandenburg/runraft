#!/usr/bin/env bash
# Start Iroh with an identity scoped to this VM/session, never to the account.
set -euo pipefail
umask 077
dir="$RUNNER_TEMP/runraft"
mkdir -p "$dir/iroh-identity"
if test -f "$dir/iroh.endpoint"; then
  # The upstream binary may fall back to ephemeral keys on a read error.
  # Require both files and check the announced identity before accepting restart.
  test -s "$dir/iroh-identity/irohssh_ed25519"
  test -s "$dir/iroh-identity/irohssh_ed25519.pub"
fi
RUST_LOG=warn nohup "$dir/iroh-ssh" server --ssh-port 22222 --persist \
  --key-dir "$dir/iroh-identity" >"$dir/iroh.log" 2>&1 </dev/null &
pid=$!
endpoint=""
for ((i=0;i<45;i++)); do
  if ! kill -0 "$pid" 2>/dev/null; then
    echo "Iroh did not announce a valid endpoint; see session-local diagnostics" >&2
    exit 1
  fi
  endpoint=$(sed -nE 's/.*iroh-ssh runner@([a-f0-9]{64}).*/\1/p' "$dir/iroh.log" | head -n1)
  [[ "$endpoint" =~ ^[a-f0-9]{64}$ ]] && break
  sleep 1
done
if ! [[ "$endpoint" =~ ^[a-f0-9]{64}$ ]] || \
   ! test -s "$dir/iroh-identity/irohssh_ed25519" || \
   ! test -s "$dir/iroh-identity/irohssh_ed25519.pub"; then
  kill "$pid" 2>/dev/null || true
  echo "Iroh did not announce a valid endpoint; see session-local diagnostics" >&2
  exit 1
fi
if test -f "$dir/iroh.endpoint" && [[ "$(cat "$dir/iroh.endpoint")" != "$endpoint" ]]; then
  kill "$pid" 2>/dev/null || true
  echo "Iroh endpoint changed; refusing to restart with a different identity" >&2
  exit 1
fi
printf '%s\n' "$endpoint" > "$dir/iroh.endpoint.tmp"
mv "$dir/iroh.endpoint.tmp" "$dir/iroh.endpoint"
printf '%s\n' "$pid" > "$dir/tunnel.pid.tmp"
mv "$dir/tunnel.pid.tmp" "$dir/tunnel.pid"
echo "Iroh endpoint ready"
