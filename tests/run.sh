#!/usr/bin/env bash
# Real Go CLI (built with -tags e2e), lifecycle against a fake gh, rsync and shell quoting. No network.
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
source "$(dirname "$0")/onboarding.sh"
readme_check README.md
# Use a tracked fixture so invalid examples cannot fail only the tracked-script check.
mkdir -p "$tmp/readme/tests"
git init -q "$tmp/readme"
cp tests/check.sh "$tmp/readme/tests/"
git -C "$tmp/readme" add tests/check.sh
sed 's/^runraft trust$/runraft trust  # review first  /' README.md > "$tmp/readme/README.md"
readme_check "$tmp/readme/README.md"
for bad in 'runraft trusted-broken' 'runraft trust --extra' 'runraft trust#suffix'; do
  sed "0,/^runraft trust$/s/^runraft trust$/$bad/" README.md > "$tmp/readme/README.md"
  if readme_check "$tmp/readme/README.md" 2>/dev/null; then exit 1; fi
done
# Replace only the quick-start run command, leaving the introductory example intact.
sed '/^## Quick start$/,/^## More about the CLI$/s|^runraft run -- sh tests/check.sh$|runraft run -- sh tests/check.sh --extra|' README.md > "$tmp/readme/README.md"
if readme_check "$tmp/readme/README.md" 2>/dev/null; then exit 1; fi
echo "PASS: exact quick-start commands with optional trailing comments"
repo="$tmp/controller"
export HOME="$tmp/home" WORKER="$tmp/worker"
export PATH="$tmp:$HOME/.local/bin:/usr/local/bin:/usr/bin:/bin"
export GIT_CONFIG_GLOBAL="$tmp/gitconfig" XDG_CACHE_HOME="$tmp/cache"
mkdir -p "$repo" "$WORKER" "$HOME"
cp "$1" "$repo/runraft"
cat > "$tmp/gh" <<'SH'
#!/usr/bin/env bash
# Synthetic GitHub: dispatch, run status (FAKE_STATUS applies to runs from earlier processes) and artifact.
set -eu
parent=$PPID
cd "$WORKER"
mkdir -p runs
run_sid() { cut -d' ' -f1 "runs/$1"; }
case "$1 $2" in
  "api repos/example/demo") echo '{"full_name":"example/demo","default_branch":"main","permissions":{"push":true}}' ;;
  "api repos/example/demo/actions/workflows/remote.yml") echo '{"state":"active"}' ;;
  "workflow run")
    for arg; do [[ $arg != session=* ]] || sid=${arg#session=}; done
    name=$(basename "$(dirname "$(grep -l "\"$sid\"" "$CONTROLLER"/.runraft/instances/*/session.json)")")
    echo "$sid $parent" > "runs/$(( $(ls runs | wc -l) + 1 ))"
    if [[ -n ${FAKE_ACK:-} ]]; then
      # Block like a slow cold start until the test has seen the progress marker.
      echo "progress-marker $name" >&2
      for _ in {1..1200}; do [[ ! -e $FAKE_ACK ]] || break; sleep .05; done
      [[ -e $FAKE_ACK ]] || { echo "test never acknowledged the progress marker" >&2; exit 1; }
    fi
    echo "$name" >> dispatch
    ;;
  "run list")
    printf '['
    for f in runs/*; do
      [[ $f == runs/'*' ]] && break
      printf '%s{"databaseId":%s,"displayTitle":"RunRaft %s"}' "${sep:-}" "${f#runs/}" "$(run_sid "${f#runs/}")"
      sep=,
    done
    echo ']'
    ;;
  "run download")
    n=$3
    while [[ $1 != -D ]]; do shift; done
    host=$(printf 'b%.0s' {1..64})
    echo '{"session":"'"$(run_sid "$n")"'","run_id":"'"$n"'","host":"'"$host"'","transport":"iroh","user":"runner","port":22,"host_key":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample"}' > "$2/endpoint.json"
    ;;
  api*)
    n=${2##*/}
    if [[ $2 == */artifacts ]]; then
      n=$(basename "$(dirname "$2")")
      echo '{"artifacts":[{"name":"runraft-'"$(run_sid "$n")"'","expired":false}]}'
      exit 0
    fi
    status=active
    [[ $(cut -d' ' -f2 "runs/$n") == "$parent" ]] || status=${FAKE_STATUS:-active}
    [[ $status != unknown ]] || { echo "uncertain API response" >&2; exit 1; }
    if [[ $status == active ]]; then
      echo '{"status":"in_progress","conclusion":null,"html_url":"https://example.test/run","run_attempt":1}'
    else
      echo '{"status":"completed","conclusion":"'"$status"'","html_url":"https://example.test/run","run_attempt":1}'
    fi
    ;;
  *) echo "unexpected gh call: $*" >&2; exit 1 ;;
esac
SH
chmod +x "$tmp/gh"
export GH_TOKEN=synthetic CONTROLLER="$repo"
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
root=$(git rev-parse --show-toplevel)
trusted() { git config --global --null --get-all runraft.trustedRoot | tr '\0' '\n'; }

# Grant is refused for a changed origin and for non-Git folders, without any dispatch.
git remote set-url origin https://github.com/example/other.git
if "$cli" trust 2>"$tmp/denied"; then exit 1; fi
grep -q 'must match the controller repository' "$tmp/denied"
[[ -z $(trusted) ]]
git remote set-url origin https://github.com/example/demo.git
(cd "$tmp" && if "$cli" trust 2>"$tmp/denied"; then exit 1; fi)
grep -q 'not an eligible Git checkout' "$tmp/denied"
# A checkout cannot grant itself trust through repository-local config.
git config --local --add runraft.trustedRoot "$root"
if "$cli" run -- true 2>"$tmp/denied"; then exit 1; fi
grep -q 'runraft trust' "$tmp/denied"
git config --local --unset-all runraft.trustedRoot

# Trust alone starts no compute; repeating it keeps exactly one entry beside others.
git config --global --add runraft.trustedRoot "/elsewhere/re.gex[1]"
git config --global --add runraft.trustedRoot "$root"
"$cli" trust | tee "$tmp/granted"
"$cli" trust > /dev/null
grep -qF "$root" "$tmp/granted"
[[ $(trusted | grep -cFx "$root") == 1 && $(trusted | grep -cFx "/elsewhere/re.gex[1]") == 1 ]]
[[ ! -e "$WORKER/dispatch" ]]
# Untrust removes the root only, allows revoke after an origin change and blocks the next run.
git remote set-url origin https://github.com/example/other.git
"$cli" untrust | tee "$tmp/revoked"
git remote set-url origin https://github.com/example/demo.git
grep -qF "$root" "$tmp/revoked"
grep -q 'not erased' "$tmp/revoked"
[[ $(trusted) == "/elsewhere/re.gex[1]" ]]
if "$cli" run -- true 2>"$tmp/denied"; then exit 1; fi
grep -q 'untrusted workspace' "$tmp/denied"
[[ ! -e "$WORKER/dispatch" && ! -e "$WORKER/events" ]]
"$cli" untrust | grep -q 'nothing changed'
"$cli" trust > /dev/null
code=0
"$cli" run -- sh -c 'cat input; printf "<%s>" "$@"; echo marker >&2; exit 42' test \
  "it's" 'a b' '' '$(false)' '--flag' >"$tmp/out" 2>"$tmp/err" || code=$?
[[ $code == 42 && $(cat "$tmp/out") == $'first\n'"<it's><a b><><\$(false)><--flag>" ]]
grep -qx marker "$tmp/err"
# Hold the only workspace lock and wait for the CLI to reach flock after preflight.
locks=("$XDG_CACHE_HOME"/runraft/*.lock)
[[ ${#locks[@]} == 1 && -f ${locks[0]} ]]
exec 9<"${locks[0]}"
flock -x 9
"$cli" run -- true 9<&- 2>"$tmp/queued" &
queued=$!
waiting() {
  local fd
  for fd in /proc/"$queued"/fd/*; do
    if [[ $fd -ef ${locks[0]} ]]; then return 0; fi
  done
  return 1
}
for _ in {1..200}; do waiting && break; sleep .05; done
waiting
"$cli" untrust
exec 9<&-
if wait "$queued"; then exit 1; fi
grep -q 'untrusted workspace' "$tmp/queued"
if grep -q 'Preparing worker' "$tmp/queued"; then exit 1; fi
[[ $(cat "$WORKER/events") == 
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

# A cold start must show progress on stderr while the worker is still starting.
ack="$tmp/ack"
FAKE_ACK="$ack" "$cli" run --name streamer -- sh -c 'echo remote-out; exit 42' >"$tmp/out" 2>"$tmp/err" &
pid=$!
for _ in {1..600}; do grep -q '^progress-marker streamer' "$tmp/err" && break; sleep .05; done
grep -q '^progress-marker streamer' "$tmp/err"
kill -0 "$pid"
before=$(grep -cx exec "$WORKER/events")
grep -q 'Preparing worker streamer' "$tmp/err"
touch "$ack"
code=0
wait "$pid" || code=$?
[[ $code == 42 && $(cat "$tmp/out") == remote-out && $(grep -cx exec "$WORKER/events") == $((before + 1)) ]]
grep -q 'Synced .* files to streamer' "$tmp/err"
echo "PASS: trust/untrust, denied inputs, progress before completion, exact stdout and exit 42"

# Exercise the exact documented command from a nested directory through PATH.
mkdir -p "$HOME/.local/bin" tests
ln -s "$cli" "$HOME/.local/bin/runraft"
runraft skill > "$tmp/instructions"
grep -Fxq "runraft run -- ${RUN_CMD[*]}" "$tmp/instructions"
cat > tests/check.sh <<'SH'
test $# -eq 0
echo skill-example-ok
printf 'Ran 1 test in 0.0s\nOK\n' >&2
SH
[[ $(cat "$WORKER/dispatch") == $'runraft\nrunraft\nother\nstreamer' ]]
code=0
runraft run -- "${RUN_CMD[@]}" > "$tmp/example" 2> "$tmp/example.err" || code=$?
[[ $code == 0 && $(cat "$tmp/example") == skill-example-ok ]]
suite_passed "$tmp/example.err"
[[ $(grep -c '^runraft$' "$WORKER/dispatch") == 2 ]]
echo "PASS: README command on synthetic worker, pass signal and exit 0"
if [[ -n ${GITHUB_OUTPUT:-} ]]; then echo 'example=passed (exit 0)' >> "$GITHUB_OUTPUT"; fi
sync\nexec' ]]
"$cli" trust
echo "PASS: queued command denied before worker preparation and sync"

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

# A cold start must show progress on stderr while the worker is still starting.
ack="$tmp/ack"
FAKE_ACK="$ack" "$cli" run --name streamer -- sh -c 'echo remote-out; exit 42' >"$tmp/out" 2>"$tmp/err" &
pid=$!
for _ in {1..600}; do grep -q '^progress-marker streamer' "$tmp/err" && break; sleep .05; done
grep -q '^progress-marker streamer' "$tmp/err"
kill -0 "$pid"
before=$(grep -cx exec "$WORKER/events")
grep -q 'Preparing worker streamer' "$tmp/err"
touch "$ack"
code=0
wait "$pid" || code=$?
[[ $code == 42 && $(cat "$tmp/out") == remote-out && $(grep -cx exec "$WORKER/events") == $((before + 1)) ]]
grep -q 'Synced .* files to streamer' "$tmp/err"
echo "PASS: trust/untrust, denied inputs, progress before completion, exact stdout and exit 42"

# Exercise the exact documented command from a nested directory through PATH.
mkdir -p "$HOME/.local/bin" tests
ln -s "$cli" "$HOME/.local/bin/runraft"
runraft skill > "$tmp/instructions"
grep -Fxq "runraft run -- ${RUN_CMD[*]}" "$tmp/instructions"
cat > tests/check.sh <<'SH'
test $# -eq 0
echo skill-example-ok
printf 'Ran 1 test in 0.0s\nOK\n' >&2
SH
[[ $(cat "$WORKER/dispatch") == $'runraft\nrunraft\nother\nstreamer' ]]
code=0
runraft run -- "${RUN_CMD[@]}" > "$tmp/example" 2> "$tmp/example.err" || code=$?
[[ $code == 0 && $(cat "$tmp/example") == skill-example-ok ]]
suite_passed "$tmp/example.err"
[[ $(grep -c '^runraft$' "$WORKER/dispatch") == 2 ]]
echo "PASS: README command on synthetic worker, pass signal and exit 0"
if [[ -n ${GITHUB_OUTPUT:-} ]]; then echo 'example=passed (exit 0)' >> "$GITHUB_OUTPUT"; fi
