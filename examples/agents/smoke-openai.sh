#!/usr/bin/env bash
# Explicitly opt-in, billable OpenAI inference check. No agent edits.
set +x
set -euo pipefail
umask 077
cd "$(dirname "$0")/../.."
unset token
token="${OPENAI_API_KEY:?Configure the OPENAI_API_KEY secret first}"
unset OPENAI_API_KEY GITHUB_COPILOT_OAUTH_TOKEN
model="${RUNRAFT_AGENT_MODEL:?Select an OpenCode openai/model identifier}"
if [[ ! "$model" =~ ^openai/[a-zA-Z0-9._-]+$ ]]; then
  echo "Expected a full openai/model identifier" >&2
  exit 2
fi
case "$token" in *$'\n'*|*$'\r'*) echo "Expected a single-line key" >&2; exit 2 ;; esac
name=openai-smoke
if [[ -e ".runraft/instances/$name" || -L ".runraft/instances/$name" ]]; then
  echo "Existing smoke instance; stop it explicitly before proceeding" >&2
  exit 1
fi
cleanup() {
  task down NAME="$name" || { echo "Cancellation not confirmed" >&2; return 1; }
}
trap 'rc=$?; trap - EXIT; cleanup || rc=1; exit "$rc"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
task up NAME="$name" TIMEOUT=10
task exec NAME="$name" -- bash -c "$(cat examples/agents/install-worker.sh)" </dev/null
printf '%s\n' "$token" |
  task exec NAME="$name" -- bash -c "$(cat examples/agents/bootstrap.sh)" sh openai
unset token
nonce=$(python3 -c 'import secrets; print("RUNRAFT_" + secrets.token_hex(8))')
# Use an empty disposable workspace, never the source tree. No auto/YOLO flags.
# Store raw output only in the private remote directory; suppress all error text.
task exec NAME="$name" -- bash -c "$(cat examples/agents/smoke-request.sh)" sh "$model" "$nonce" </dev/null
echo "OPENAI_SMOKE_PASS: authenticated native V2 inference verified"
