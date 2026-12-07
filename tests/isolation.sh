#!/usr/bin/env bash
# Two live, independent sessions belonging to this authorized test repository.
set -euo pipefail
scratch=$(mktemp -d)
origin=$(git remote get-url origin)
cleanup() {
  local failed=0
  for checkout in a b; do
    if test -f "$scratch/$checkout/.runraft/instances/runraft/session.json"; then
      (cd "$scratch/$checkout" && task down) || failed=1
    fi
  done
  if (( failed == 0 )); then rm -rf "$scratch"; else echo "Isolation cleanup not confirmed" >&2; fi
  return "$failed"
}
trap 'cleanup' EXIT
for checkout in a b; do
  git clone --quiet --local --no-hardlinks . "$scratch/$checkout"
  git -C "$scratch/$checkout" checkout --quiet --detach "$GITHUB_SHA"
  git -C "$scratch/$checkout" remote set-url origin "$origin"
done
(cd "$scratch/a" && task up TIMEOUT=8)
(cd "$scratch/b" && task up TIMEOUT=8)
python3 - "$scratch" <<'PY'
import json
from pathlib import Path
import sys
root = Path(sys.argv[1])
a, b = [root / n / ".runraft" / "instances" / "runraft" for n in ("a", "b")]
metadata = [json.loads((d / "endpoint.json").read_text()) for d in (a, b)]
for field in ("session", "run_id", "host", "host_key"):
    assert metadata[0][field] != metadata[1][field], f"Shared {field}"
assert (a / "id_ed25519.pub").read_text() != (b / "id_ed25519.pub").read_text()
for target, other in ((a, b), (b, a)):
    config = (target / "ssh_config").read_text().splitlines()
    # Use the correct target identity/pin, but only the other session's key.
    # Direct SSH never shares Ansible's control socket.
    (target / "cross_config").write_text("\n".join(
        '  IdentityFile "' + str(other / "id_ed25519") + '"' if line.startswith("  IdentityFile ") else line
        for line in config) + "\n")
    (target / "cross_config").chmod(0o600)
print("Distinct run IDs, endpoint identities, host keys and controller keys verified")
PY
marker="/tmp/runraft-isolation-$(python3 -c 'import uuid; print(uuid.uuid4().hex)')"
for checkout in a b; do
  config="$scratch/$checkout/.runraft/instances/runraft/ssh_config"
  ssh -n -F "$config" runraft "test ! -e '$marker' && printf '%s' '$checkout' > '$marker'" </dev/null
done
for checkout in a b; do
  state="$scratch/$checkout/.runraft/instances/runraft"
  test "$(ssh -n -F "$state/ssh_config" runraft cat "$marker" </dev/null)" = "$checkout"
  if timeout 35s ssh -n -F "$state/cross_config" runraft true </dev/null >"$scratch/$checkout.denied" 2>&1; then
    echo "Cross-session SSH access unexpectedly succeeded"; exit 1
  fi
  grep -qi 'Permission denied (publickey)' "$scratch/$checkout.denied"
  ssh -n -F "$state/ssh_config" runraft "rm -f '$marker'" </dev/null
done
echo "ISOLATION_PASS: both owners connect, both cross-session keys rejected, separate writable state"
cleanup
trap - EXIT
