#!/usr/bin/env bash
# Remote script. The secret is a single line on stdin, never an argument.
set +x
set -euo pipefail
umask 077
root="$HOME/.runraft-agent-example"
export PATH="$root/bin:$PATH"
export XDG_DATA_HOME="$root/data" XDG_CONFIG_HOME="$root/config"
export XDG_STATE_HOME="$root/state" XDG_CACHE_HOME="$root/cache"
IFS= read -r GITHUB_COPILOT_OAUTH_TOKEN
test -n "$GITHUB_COPILOT_OAUTH_TOKEN"
export GITHUB_COPILOT_OAUTH_TOKEN
# Suppress native installer output in case an upstream CLI prints secrets.
python3 "$root/bin/credenvoy.py" install --agents opencode-v1 \
  --provider github-copilot --auth oauth >/dev/null 2>&1 || {
    echo "Credential installation failed; no raw credential diagnostics published" >&2
    exit 1
  }
# Check exact delivery and the native V1 shape without exposing the value.
python3 - <<'PY'
import json, os, stat
from pathlib import Path
p = Path(os.environ["XDG_DATA_HOME"]) / "opencode" / "auth.json"
a = json.loads(p.read_text())["github-copilot"]
token = os.environ["GITHUB_COPILOT_OAUTH_TOKEN"]
assert a["type"] == "oauth"
assert a["access"] == a["refresh"] == token
assert a["expires"] == 0
assert stat.S_IMODE(p.stat().st_mode) == 0o600
PY
unset GITHUB_COPILOT_OAUTH_TOKEN
echo "AUTH_BOOTSTRAP_PASS: exact credential received; native private auth store verified"
