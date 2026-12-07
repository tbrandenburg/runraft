#!/usr/bin/env bash
# Bounded recovery of Iroh only. No replacement VM and no replay of SSH commands.
set -euo pipefail
dir="$RUNNER_TEMP/runraft"
transport=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["transport"])' "$dir/endpoint.json")
restarts=0
while (( $(date +%s) < RUNRAFT_DEADLINE )); do
  pid=$(cat "$dir/tunnel.pid")
  ssh_pid=$(sudo cat "$dir/sshd.pid")
  if ! sudo kill -0 "$ssh_pid" 2>/dev/null; then
    echo "OpenSSH daemon stopped; ending session" >&2
    exit 1
  fi
  if ! kill -0 "$pid" 2>/dev/null || [[ "$(ps -o stat= -p "$pid" 2>/dev/null || true)" == Z* ]]; then
    if [[ "$transport" != iroh ]] || (( restarts >= 3 )); then
      echo "Transport stopped or recovery budget exhausted" >&2
      exit 1
    fi
    restarts=$((restarts + 1))
    echo "Recovering Iroh ($restarts/3)"
    sleep "$restarts"
    if (( $(date +%s) + 10 >= RUNRAFT_DEADLINE )); then
      break
    fi
    bash scripts/iroh-start.sh || { echo "Iroh recovery failed" >&2; exit 1; }
  fi
  sleep 2
done
echo "Requested session lifetime reached"
