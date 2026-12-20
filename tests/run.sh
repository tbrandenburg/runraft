#!/usr/bin/env bash
# Real Go CLI, Python lifecycle, rsync and shell quoting. No network.
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
repo="$tmp/controller"
export HOME="$tmp/home" WORKER="$tmp/worker" PATH="$tmp:$PATH"
export GIT_CONFIG_GLOBAL="$tmp/gitconfig" XDG_CACHE_HOME="$tmp/cache"
mkdir -p "$repo/scripts" "$WORKER" "$HOME"
cp "$1" "$repo/runraft"
cp scripts/instances.py "$repo/scripts/manager.py"
cp scripts/runraft.py "$repo/scripts/lifecycle.py"
cat > "$repo/scripts/instances.py" <<'PY'
import manager
manager.verify_transport = lambda install=False: None
raise SystemExit(manager.main())
PY
cat > "$repo/scripts/runraft.py" <<'PY'
from lifecycle import *
import lifecycle as real

worker = Path(os.environ["WORKER"])

def fake_view(session):
    status = os.getenv("FAKE_STATUS", "active")
    if status == "unknown":
        raise RuntimeError("uncertain API response")
    return dict(status="in_progress" if status == "active" else "completed",
                conclusion=status, attempt=1)

def fake_up(minutes):
    if real.STATE.exists():
        raise RuntimeError("unresolved session")
    real.STATE.mkdir(mode=0o700)
    real.save_session(dict(id="test", run_id=1, repo=real.repo_name()))
    for name in ("ready", "ssh_config"):
        (real.STATE / name).touch(mode=0o600)
    with (worker / "dispatch").open("a") as log:
        print(real.INSTANCE_NAME, file=log)

if __name__ == "__main__":
    real.view = fake_view
    real.up = fake_up
    real.main()
PY
cat > "$tmp/ssh" <<'SH'
#!/usr/bin/env bash
set -eu
cd "$WORKER"
while [[ $1 != runraft ]]; do shift; done
shift
case "$1" in
  true) exit 0 ;;
  rsync)
    [[ -z ${FAIL_SYNC:-} ]] || exit 23
    echo sync >> events
    exec "$@"
    ;;
  *)
    echo exec >> events
    exec sh -c "exec $1"
    ;;
esac
SH
chmod +x "$tmp/ssh"
for dir in "$repo" "$tmp/project"; do
  git init -q "$dir"
  git -C "$dir" remote add origin https://github.com/example/demo.git
done
mkdir "$tmp/project/sub dir"
cd "$tmp/project/sub dir"
echo first > input
cli="$repo/runraft"
if "$cli" run -- true; then exit 1; fi
[[ ! -e "$WORKER/dispatch" ]]
git config --global --add runraft.trustedRoot "$(git rev-parse --show-toplevel)"
code=0
"$cli" run -- sh -c 'cat input; printf "<%s>" "$@"; echo marker >&2; exit 42' test \
  "it's" 'a b' '' '$(false)' '--flag' >"$tmp/out" 2>"$tmp/err" || code=$?
[[ $code == 42 && $(cat "$tmp/out") == $'first\n'"<it's><a b><><\$(false)><--flag>" ]]
grep -qx marker "$tmp/err"
for mode in unknown cancelled; do
  if FAKE_STATUS="$mode" "$cli" run -- true; then exit 1; fi
done
if FAIL_SYNC=1 "$cli" run -- true; then exit 1; fi
[[ $(grep -cx exec "$WORKER/events") == 1 && $(cat "$WORKER/dispatch") == runraft ]]

# A concurrent sync must not change the first command's view of its input.
"$cli" run -- sh -c 'touch "$HOME/started"; while ! test -f "$HOME/release"; do sleep .05; done; grep -qx first input' &
first=$!
wait_for() {
  for _ in {1..200}; do [[ ! -e "$1" ]] || return 0; sleep .05; done
  return 1
}
wait_for "$HOME/started"
echo second > input
"$cli" run -- grep -qx second input &
second=$!
sleep 1
touch "$HOME/release"
wait "$first"
wait "$second"
[[ $(cat "$WORKER/dispatch") == runraft ]]

"$cli" run -- sh -c 'touch "$HOME/running"; exec sleep 30' &
pid=$!
wait_for "$HOME/running"
kill -TERM "$pid"
code=0
wait "$pid" || code=$?
[[ $code == 143 && $(grep -cx exec "$WORKER/events") == 4 ]]
FAKE_STATUS=timed_out "$cli" run -- true
"$cli" run --name other -- true
[[ $(cat "$WORKER/dispatch") == $'runraft\nrunraft\nother' ]]
echo "PASS: cold start, reuse, exact argv, exit 42, uncertain state, failed sync, serialization, interruption, expiration and named worker"

# Exercise the exact documented command from a nested directory through PATH.
mkdir -p "$HOME/.local/bin" tests
ln -s "$cli" "$HOME/.local/bin/runraft"
export PATH="$HOME/.local/bin:$PATH"
runraft skill install
grep -Fxq 'runraft run -- python3 -m unittest discover -s tests' "$HOME/.agents/skills/runraft/SKILL.md"
cat > tests/test_skill.py <<'PY'
import sys
import unittest

class Example(unittest.TestCase):
    def test_command(self):
        self.assertEqual(sys.argv[1:], ["discover", "-s", "tests"])
        print("skill-example-ok")
PY
runraft run -- python3 -m unittest discover -s tests > "$tmp/example"
[[ $(cat "$tmp/example") == skill-example-ok ]]
echo "PASS: embedded example on synthetic worker, exact arguments and exit 0"
if [[ -n ${GITHUB_OUTPUT:-} ]]; then echo 'example=passed (exit 0)' >> "$GITHUB_OUTPUT"; fi
