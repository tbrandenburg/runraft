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
jq -es --arg answer "$2" '(any(.[]; .type == "error" or .type == "tool" or .type == "tool_use") | not)
  and ([.[] | select(.type == "text") | .part.text] | join("") | gsub("^\\s+|\\s+$"; "")) == $answer' \
  "$root/smoke.jsonl" >/dev/null 2>&1 || {
  echo "OpenCode response verification failed; raw output suppressed" >&2
  exit 1
}
test -z "$(find . -mindepth 1 -print -quit)"
rm -f "$root/smoke.jsonl" "$root/smoke.stderr"
