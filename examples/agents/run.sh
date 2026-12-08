#!/usr/bin/env bash
# Run from a trusted checkout. Default mode uses fake credentials only.
set +x
set -euo pipefail
umask 077
cd "$(dirname "$0")/../.."
mode="${1:---synthetic}"
case "$mode" in
  --synthetic) mode=synthetic ;;
  --live) mode=live ;;
  *) echo "Usage: bash examples/agents/run.sh [--synthetic|--live]" >&2; exit 2 ;;
esac
# Keep the token a non-exported shell variable, not Dagu/gh/Task environment.
unset token
# Prevent an inherited export attribute on a shell variable named token.
token=""
if [[ "$mode" = live ]]; then
  token="${GITHUB_COPILOT_OAUTH_TOKEN:?Supply your authorized upstream Copilot OAuth token locally}"
  test -n "${RUNRAFT_AGENT_MODEL:?Set a full github-copilot/model identifier}"
  case "$RUNRAFT_AGENT_MODEL" in github-copilot/*) ;; *) exit 2 ;; esac
else
  token="synthetic-runraft-$(python3 -c 'import secrets; print(secrets.token_hex(24))')"
fi
unset GITHUB_COPILOT_OAUTH_TOKEN
case "$token" in *$'\n'*|*$'\r'*) echo "Expected a single-line token" >&2; exit 2 ;; esac
# Never adopt or cancel someone else's existing named session.
for n in agent-1 agent-2; do
  if [[ -e ".runraft/instances/$n" || -L ".runraft/instances/$n" ]]; then
    echo "$n already exists; stop it explicitly before starting the example" >&2; exit 1
  fi
done
# This directory is private and git-ignored; patches may include sensitive data.
out=$(mktemp -d "$PWD/.agent-results.XXXXXXXX")
export RUNRAFT_AGENT_OUTPUT="$out" RUNRAFT_AGENT_MODE="$mode"
export RUNRAFT_AGENT_BASE="$(git rev-parse HEAD)"
# Synthetic execution has no model dependency, but all DAG settings are explicit.
if [[ "$mode" = synthetic ]]; then export RUNRAFT_AGENT_MODEL=unused; else export RUNRAFT_AGENT_MODEL; fi
export DAGU_HOME="$out/dagu-home"
# A local Dagu installation may be supplied. CI uses the checked release.
if ! command -v dagu >/dev/null; then
  bash examples/agents/install-dagu.sh "$out/bin"
  export PATH="$out/bin:$PATH"
fi
cleanup() {
  local failed=0
  for n in agent-1 agent-2; do
    task down NAME="$n" || failed=1
  done
  if (( failed )); then echo "Cleanup not confirmed; inspect task status" >&2; fi
  return "$failed"
}
trap 'rc=$?; trap - EXIT; cleanup || rc=1; exit "$rc"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
task up NAME=agent COUNT=2 TIMEOUT=45
# Both workers get the same committed source baseline, not uncommitted files
# or the controller's GitHub credentials. A bundle needs no repository access.
git bundle create "$out/base.bundle" HEAD
for n in agent-1 agent-2; do
  task exec NAME="$n" -- bash -c "$(cat examples/agents/install-worker.sh)" </dev/null
  printf '%s\n' "$token" |
    task exec NAME="$n" -- bash -c "$(cat examples/agents/bootstrap.sh)"
  scp -F ".runraft/instances/$n/ssh_config" "$out/base.bundle" \
    runraft:.runraft-agent-example/base.bundle </dev/null
  task exec NAME="$n" -- bash -c '
    set -e
    root="$HOME/.runraft-agent-example"
    git clone --quiet "$root/base.bundle" "$root/work"
    git -C "$root/work" checkout --quiet --detach "$1"
    git -C "$root/work" remote remove origin
    rm -f "$root/base.bundle"
  ' sh "$RUNRAFT_AGENT_BASE" </dev/null
done
unset token
rm -f "$out/base.bundle"
# The Dagu runtime does not implicitly inherit arbitrary controller variables.
# Render only nonsecret values, then start Dagu with a minimal environment.
dag=$(python3 examples/agents/render-dag.py)
dagu_bin=$(command -v dagu)
env -i HOME="$HOME" PATH="$PATH" DAGU_HOME="$DAGU_HOME" "$dagu_bin" validate "$dag"
env -i HOME="$HOME" PATH="$PATH" DAGU_HOME="$DAGU_HOME" "$dagu_bin" start "$dag"
test -f "$out/agent-1.patch"
test -f "$out/agent-2.patch"
echo "AGENTS_PASS: completed $mode workflow; private results: $out"
