#!/usr/bin/env bash
# The agent DAG renderer copies only explicit nonsecret settings and rejects unsafe values.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
render=examples/agents/render-dag.sh
template=examples/agents/agents.yaml
base=$(printf 'a%.0s' {1..40})
secrets=(OPENAI_API_KEY GITHUB_COPILOT_OAUTH_TOKEN GH_TOKEN GITHUB_TOKEN)

settings() {
  env -i PATH=/usr/bin:/opt/bin:"$PATH" HOME=/home/user RUNRAFT_AGENT_OUTPUT="/tmp/private path" \
    RUNRAFT_AGENT_MODE=synthetic RUNRAFT_AGENT_BASE="$base" RUNRAFT_AGENT_MODEL=unused \
    OPENAI_API_KEY=synthetic-openai-never-copy GITHUB_COPILOT_OAUTH_TOKEN=synthetic-secret-never-copy \
    GH_TOKEN=synthetic-github-never-copy GITHUB_TOKEN=synthetic-actions-never-copy "$@"
}
rejected() { ! "$@" >/dev/null 2>&1; }
absent() { ! grep -q "$1" <<<"$result"; }

result=$(settings "$BASH" "$render" "$template" /checkout/examples/agents)
grep -qxF 'working_dir: "/checkout/examples/agents"' <<<"$result"
grep -qxF 'dotenv: []' <<<"$result"
grep -qF 'depends: [preflight]' <<<"$result"
for name in HOME PATH RUNRAFT_AGENT_OUTPUT RUNRAFT_AGENT_MODE RUNRAFT_AGENT_BASE RUNRAFT_AGENT_MODEL; do
  grep -q "^  $name: " <<<"$result"
done
for name in "${secrets[@]}"; do
  absent "$name"
  absent never-copy
done
for value in '$HOME' '`whoami`' $'line\nbreak'; do
  rejected settings RUNRAFT_AGENT_OUTPUT="$value" "$BASH" "$render" "$template" /checkout
done
for key in HOME PATH RUNRAFT_AGENT_OUTPUT RUNRAFT_AGENT_MODE RUNRAFT_AGENT_BASE RUNRAFT_AGENT_MODEL; do
  rejected settings "$key=" "$BASH" "$render" "$template" /checkout
done
rejected settings RUNRAFT_AGENT_MODE=other "$BASH" "$render" "$template" /checkout
rejected settings RUNRAFT_AGENT_BASE=xyz "$BASH" "$render" "$template" /checkout
echo "AGENT_DAG_PASS"
