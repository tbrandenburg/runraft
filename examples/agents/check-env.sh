#!/usr/bin/env bash
# Fail before the fan-out if the actual Dagu step environment is incomplete.
set -euo pipefail
test -n "$RUNRAFT_AGENT_OUTPUT"
test -d "$RUNRAFT_AGENT_OUTPUT"
test -n "$RUNRAFT_AGENT_MODEL"
case "$RUNRAFT_AGENT_MODE" in synthetic|live) ;; *) exit 2 ;; esac
command -v task >/dev/null
command -v python3 >/dev/null
command -v ssh >/dev/null
command -v git >/dev/null
test -z "${OPENAI_API_KEY:-}"
test -z "${GITHUB_COPILOT_OAUTH_TOKEN:-}"
test -z "${GH_TOKEN:-}"
test -z "${GITHUB_TOKEN:-}"
cd "$(dirname "$0")/../.."
test "$(git rev-parse HEAD)" = "$RUNRAFT_AGENT_BASE"
echo "DAGU_ENV_PASS: explicit settings and tools available; provider and GitHub tokens absent"
