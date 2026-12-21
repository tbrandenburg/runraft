#!/usr/bin/env bash
# Called only by the trusted integration workflow. Its always-run step owns cleanup.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
source "$here/onboarding.sh"
state="$PWD/.runraft/instances/runraft"
tmp=$(mktemp -d)
PLATFORM="$(uname -sm) ${ImageOS:-}"
RUN_URL="${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY:-}/actions/runs/${GITHUB_RUN_ID:-}"
report() {
  rc=$?
  dispatches=${dispatches:-0}
  [[ -z ${DISPATCH_LOG:-} || ! -f ${DISPATCH_LOG:-} ]] || dispatches=$(wc -l < "$DISPATCH_LOG")
  write_summary || true
  rm -rf "$tmp"
}
trap report EXIT
trap 'echo "run-live: line $LINENO failed: $BASH_COMMAND" >&2' ERR
[[ ! -e "$state" ]]
step=install
t_start=$(mono)
task install
export REAL_GH="$(command -v gh)" DISPATCH_LOG="$tmp/dispatch"
cat > "$tmp/gh" <<'SH'
#!/usr/bin/env bash
if [[ $1 == workflow && $2 == run ]]; then echo dispatch >> "$DISPATCH_LOG"; fi
exec "$REAL_GH" "$@"
SH
chmod +x "$tmp/gh"
export PATH="$HOME/.local/bin:$tmp:$PATH" GIT_CONFIG_GLOBAL="$tmp/gitconfig"
touch "$GIT_CONFIG_GLOBAL"
[[ ! -e "$state" ]]
# Minimal public fixture; controller state stays in the controller checkout.
fixture="$tmp/project"
mkdir -p "$fixture/tests"
git init -q "$fixture"
cd "$fixture"
git remote add origin "https://github.com/$GITHUB_REPOSITORY.git"
cat > tests/test_smoke.py <<'PY'
import unittest

class Smoke(unittest.TestCase):
    def test_arithmetic(self):
        self.assertEqual(1 + 1, 2)
PY
echo old > tests/obsolete.txt
touch .env
[[ -z $(git config --global --get-all runraft.trustedRoot) ]]
runraft trust
[[ -n $(git config --global --get-all runraft.trustedRoot) ]]

# Exact README command, cold.
t0=$(mono)
code=0
runraft run -- "${RUN_CMD[@]}" </dev/null >"$tmp/out" 2>"$tmp/err" || code=$?
t1=$(mono)
cold="exit $code, suite checks incomplete"
step=cold
if [[ $code != 0 ]]; then cat "$tmp/err" >&2; exit 1; fi
suite_passed "$tmp/err"
cold="exit 0, $(grep -m1 '^Ran ' "$tmp/err"), OK"
t_cold=$(elapsed "$t0" "$t1")
t_first=$(elapsed "$t_start" "$t1")
expect_one_dispatch
id=$(jq -er .run_id "$state/session.json")

# Local uncommitted edit with a unique marker, a deletion and an excluded file.
marker="marker-$$-$RANDOM"
cat > tests/test_smoke.py <<PY
import os
import unittest

class Smoke(unittest.TestCase):
    def test_arithmetic(self):
        self.assertEqual(1 + 1, 2)

    def test_synced(self):
        print("$marker")
        self.assertFalse(os.path.exists("tests/obsolete.txt"))
        self.assertFalse(os.path.exists(".env"))
PY
rm tests/obsolete.txt
t0=$(mono)
code=0
runraft run -- "${RUN_CMD[@]}" </dev/null >"$tmp/out" 2>"$tmp/err" || code=$?
t_warm=$(elapsed "$t0" "$(mono)")
warm="exit $code, edit checks incomplete"
step=warm
if [[ $code != 0 ]]; then cat "$tmp/err" >&2; exit 1; fi
suite_passed "$tmp/err"
grep -qx "$marker" "$tmp/out"
expect_one_dispatch
[[ $(jq -er .run_id "$state/session.json") == "$id" ]]
warm="exit 0, marker, deletion and .env exclusion verified"
reuse=yes

step=nested
# Nested directory, streams and intentional failure.
mkdir "nested dir"
echo nested > "nested dir/input"
cd "nested dir"
code=0
runraft run -- sh -ec '
  test "${PWD##*/}" = "nested dir"
  echo stdout-marker
  echo stderr-marker >&2
  exit 42
' </dev/null >"$tmp/out" 2>"$tmp/err" || code=$?
[[ $code == 42 && $(cat "$tmp/out") == stdout-marker ]]
grep -qx stderr-marker "$tmp/err"
expect_one_dispatch
nested=pass
cd "$fixture"

# Teardown: stop request through confirmed removal.
cleanup=failed
step=teardown
t0=$(mono)
runraft down
runraft untrust
[[ ! -e "$state" && -z $(git config --global --get-all runraft.trustedRoot) ]]
status=unknown
for _ in {1..30}; do
  status=$(gh run view "$id" -R "$GITHUB_REPOSITORY" --json status -q .status) || status=error
  [[ $status != completed ]] || break
  sleep 3
done
[[ $status == completed ]]
t_down=$(elapsed "$t0" "$(mono)")
cleanup=verified
