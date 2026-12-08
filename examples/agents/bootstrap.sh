#!/usr/bin/env bash
# Remote script. Only the provider selector is an argument; secret is stdin.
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
case "$1" in
  openai) credential=OPENAI_API_KEY; auth=api_key ;;
  github-copilot) credential=GITHUB_COPILOT_OAUTH_TOKEN; auth=oauth ;;
  *) exit 2 ;;
esac
IFS= read -r "$credential"
test -n "${!credential}"
export "$credential"
# Native installer output can contain credential material; never publish it.
python3 "$root/bin/credenvoy.py" install --agents opencode-v2 \
  --provider "$1" --auth "$auth" >/dev/null 2>&1 || {
    echo "V2 credential installation failed; no raw credential diagnostics published" >&2
    exit 1
  }
# Verify the actual V2 credential store through its native export API.
# Never write or print the exported JSON; capture it privately in memory.
python3 - "$1" "$credential" <<'PY'
import json, os, stat, subprocess, sys
from pathlib import Path
provider, name = sys.argv[1:]
expected = os.environ[name]
env = dict(os.environ)
env.pop(name, None)
try:
    result = subprocess.run(
        ["opencode", "auth", "export", "--standalone"],
        env=env, stdin=subprocess.DEVNULL, capture_output=True,
        text=True, timeout=60, check=True,
    )
    entries = json.loads(result.stdout)
    matches = [a for a in entries if a["integrationID"] == provider and a["active"]]
    if len(matches) != 1:
        raise ValueError("Expected one active provider")
    a = matches[0]["value"]
    if provider == "openai":
        if a["type"] != "key" or a["key"] != expected:
            raise ValueError("API key mismatch")
    elif a["type"] != "oauth" or a["refresh"] != expected or a["access"] != expected:
        raise ValueError("OAuth mismatch")
    p = Path(os.environ["OPENCODE_DB"])
    if not p.is_file() or stat.S_IMODE(p.stat().st_mode) & 0o077:
        raise ValueError("Database permissions")
except Exception:
    sys.exit("V2 auth verification failed; no credential output published")
PY
unset "$credential"
echo "AUTH_BOOTSTRAP_PASS: $1 exact credential received; native V2 private auth store verified"
