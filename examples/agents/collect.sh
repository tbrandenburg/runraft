#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
out="$RUNRAFT_AGENT_OUTPUT"
test -f "$out/agent-1.patch"
test -f "$out/agent-2.patch"
awk -v dir="$out" 'function first(f,  v) { getline v < f; return v + 0 }
  BEGIN {
    s1 = first(dir "/agent-1.start"); s2 = first(dir "/agent-2.start")
    e1 = first(dir "/agent-1.end"); e2 = first(dir "/agent-2.end")
    ms = s1 > s2 ? s1 : s2; me = e1 < e2 ? e1 : e2
    if (!(ms < me)) { print "Dagu steps did not overlap" > "/dev/stderr"; exit 1 }
    printf "DAGU_PARALLEL_PASS: overlapping execution for %.2fs\n", me - ms
  }'
if [[ "$RUNRAFT_AGENT_MODE" = synthetic ]]; then
  # Only synthetic changes may be automatically applied to a throwaway clone.
  git clone --quiet --no-hardlinks . "$out/review"
  git -C "$out/review" checkout --quiet --detach "$RUNRAFT_AGENT_BASE"
  for n in agent-1 agent-2; do
    git -C "$out/review" apply --check "$out/$n.patch"
    git -C "$out/review" apply "$out/$n.patch"
  done
  grep -qx 'synthetic documentation' "$out/review/examples/agents/synthetic-documentation.txt"
  grep -qx 'synthetic tests' "$out/review/examples/agents/synthetic-tests.txt"
  rm -rf "$out/review"
  echo "RECONCILIATION_PASS: both independent synthetic patches applied"
else
  echo "Live patches collected; review for secrets, malicious code and conflicts before applying."
fi
