#!/usr/bin/env bash
# Remote request. Only nonsecret model and nonce are arguments.
set +x
set -euo pipefail
umask 077
root="$HOME/.runraft-agent-example"
export PATH="$root/bin:$PATH"
export XDG_DATA_HOME="$root/data" XDG_CONFIG_HOME="$root/config"
export XDG_STATE_HOME="$root/state" XDG_CACHE_HOME="$root/cache"
export OPENCODE_DB="$root/data/opencode/opencode.db"
export OPENCODE_DISABLE_AUTOUPDATE=true
unset OPENAI_API_KEY GITHUB_COPILOT_OAUTH_TOKEN
mkdir -m 700 "$root/smoke"
cd "$root/smoke"
# Prevent the process from reading repository instructions or writing a repo.
# The expected response contains no sensitive information.
timeout --kill-after=10s 120s opencode run --standalone --format json --model "$1" \
  "Reply with exactly this text and nothing else: $2. Do not call any tools, read files, or change anything." \
  >"$root/smoke.jsonl" 2>"$root/smoke.stderr" || {
    echo "OpenCode inference failed or timed out; raw output suppressed" >&2
    exit 1
  }
python3 - "$root/smoke.jsonl" "$2" <<'PY'
import json, sys
from pathlib import Path
try:
    events = [json.loads(line) for line in Path(sys.argv[1]).read_text().splitlines() if line.strip()]
    if any(e.get("type") in ("error", "tool", "tool_use") for e in events):
        raise ValueError("Unexpected event")
    answer = "".join(e["part"]["text"] for e in events if e.get("type") == "text").strip()
    if answer != sys.argv[2]:
        raise ValueError("Unexpected response")
except Exception:
    sys.exit("OpenCode response verification failed; raw output suppressed")
PY
test -z "$(find . -mindepth 1 -print -quit)"
rm -f "$root/smoke.jsonl" "$root/smoke.stderr"
