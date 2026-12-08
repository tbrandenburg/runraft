#!/usr/bin/env bash
# Dagu controller step; never receives the provider token.
set -euo pipefail
umask 077
cd "$(dirname "$0")/../.."
name="$1"
role="$2"
case "$name:$role" in agent-1:documentation|agent-2:tests) ;; *) exit 2 ;; esac
out="$RUNRAFT_AGENT_OUTPUT"
test -z "${OPENAI_API_KEY:-}"
test -z "${GITHUB_COPILOT_OAUTH_TOKEN:-}"
# Controller monotonic clock records overlap independently of VM clocks.
python3 -c 'import time; print(time.monotonic())' >"$out/$name.start"
if [[ "$RUNRAFT_AGENT_MODE" = synthetic ]]; then
  # Deterministic work stands in for inference. Do not call a model provider.
  task exec NAME="$name" -- bash -c '
    set -e
    cd "$HOME/.runraft-agent-example/work"
    sleep 5
    mkdir -p examples/agents
    printf "synthetic %s\n" "$1" > "examples/agents/synthetic-$1.txt"
  ' sh "$role" </dev/null
else
  prompt=$(cat "examples/agents/prompts/$role.txt")
  task exec NAME="$name" -- bash -c '
    set +x
    set -euo pipefail
    umask 077
    root="$HOME/.runraft-agent-example"
    export PATH="$root/bin:$PATH"
    export XDG_DATA_HOME="$root/data" XDG_CONFIG_HOME="$root/config"
    export XDG_STATE_HOME="$root/state" XDG_CACHE_HOME="$root/cache"
    export OPENCODE_DB="$root/data/opencode/opencode.db"
    export OPENCODE_DISABLE_AUTOUPDATE=true
    cd "$root/work"
    # Do not publish agent transcripts to the orchestration log.
    opencode run --standalone --model "$1" "$2" >"$root/agent.log" 2>&1
  ' sh "$RUNRAFT_AGENT_MODEL" "$prompt" </dev/null || {
    echo "Agent failed; transcript not published" >&2; exit 1;
  }
fi
# Include new/deleted/modified files. Never push, execute or auto-merge patches.
task exec NAME="$name" -- bash -c '
  set -e
  cd "$HOME/.runraft-agent-example/work"
  git add -A
  git diff --cached --binary --no-ext-diff HEAD
' </dev/null >"$out/$name.patch.tmp"
mv "$out/$name.patch.tmp" "$out/$name.patch"
python3 -c 'import time; print(time.monotonic())' >"$out/$name.end"
echo "PATCH_PASS: $name"
