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
verify_auth() {
  local exported
  exported=$(env -u "$credential" timeout 60 opencode auth export --standalone </dev/null 2>/dev/null) || return 1
  E="${!credential}" jq -e --arg p "$1" 'env.E as $e
    | [.[] | select(.integrationID == $p and .active)] as $m
    | ($m | length) == 1 and ($m[0].value as $a
      | if $p == "openai" then $a.type == "key" and $a.key == $e
        else $a.type == "oauth" and $a.refresh == $e and $a.access == $e end)' <<<"$exported" >/dev/null || return 1
  test -f "$OPENCODE_DB" && (( (8#$(stat -c %a "$OPENCODE_DB") & 8#77) == 0 ))
}
verify_auth "$1" 2>/dev/null || {
  echo "V2 auth verification failed; no credential output published" >&2
  exit 1
}
unset "$credential"
echo "AUTH_BOOTSTRAP_PASS: $1 exact credential received; native V2 private auth store verified"
