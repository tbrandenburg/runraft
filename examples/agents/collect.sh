#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
out="$RUNRAFT_AGENT_OUTPUT"
test -f "$out/agent-1.patch"
test -f "$out/agent-2.patch"
python3 - "$out" <<'PY'
from pathlib import Path
import sys
p = Path(sys.argv[1])
start = [float((p / f"agent-{i}.start").read_text()) for i in (1, 2)]
end = [float((p / f"agent-{i}.end").read_text()) for i in (1, 2)]
assert max(start) < min(end), "Dagu steps did not overlap"
print(f"DAGU_PARALLEL_PASS: overlapping execution for {min(end)-max(start):.2f}s")
PY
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
