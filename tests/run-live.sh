#!/usr/bin/env bash
# Called only by the trusted integration workflow. Its always-run step owns cleanup.
set -euo pipefail
state="$PWD/.runraft/instances/runraft"
tmp=$(mktemp -d)
first=skipped second=skipped reuse=unverified dispatches=0
report() {
  {
    echo "### Live runraft run on Ubuntu 24.04 · $GITHUB_SHA"
    echo '| Check | Expected | Actual |'
    echo '| --- | --- | --- |'
    echo "| Cold exit | 42 | $first |"
    echo "| Edited rerun | 0 | $second |"
    echo "| Dispatches | 1 | $dispatches |"
    echo "| Same run ID | yes | $reuse |"
    echo "| Streams, nested directory, edits, deletion and exclusion | pass | ${result:-failed} |"
  } >> "$GITHUB_STEP_SUMMARY"
  rm -rf "$tmp"
}
trap report EXIT
[[ ! -e "$state" ]]
task install
export REAL_GH="$(command -v gh)" DISPATCH_LOG="$tmp/dispatch"
cat > "$tmp/gh" <<'SH'
#!/usr/bin/env bash
if [[ $1 == workflow && $2 == run ]]; then echo dispatch >> "$DISPATCH_LOG"; fi
exec "$REAL_GH" "$@"
SH
chmod +x "$tmp/gh"
export PATH="$HOME/.local/bin:$tmp:$PATH" GIT_CONFIG_GLOBAL="$tmp/gitconfig"
git init -q "$tmp/project"
cd "$tmp/project"
git remote add origin "https://github.com/$GITHUB_REPOSITORY.git"
git config --global --add runraft.trustedRoot "$(git rev-parse --show-toplevel)"
mkdir "nested dir"
cd "nested dir"
echo before > input
touch remove-me .env
first=0
runraft run -- sh -ec '
  test "${PWD##*/}" = "nested dir"
  grep -qx before input
  test -f remove-me
  test ! -e .env
  echo stdout-marker
  echo stderr-marker >&2
  exit 42
' </dev/null >"$tmp/out" 2>"$tmp/err" || first=$?
if [[ -f $DISPATCH_LOG ]]; then dispatches=$(wc -l < "$DISPATCH_LOG"); fi
if [[ $first != 42 ]]; then cat "$tmp/err" >&2; exit 1; fi
[[ $(cat "$tmp/out") == stdout-marker ]]
grep -qx stderr-marker "$tmp/err"
id=$(jq -er .run_id "$state/session.json")
echo after > input
rm remove-me
second=0
runraft run -- sh -ec 'grep -qx after input; test ! -e remove-me; test ! -e .env' </dev/null || second=$?
dispatches=$(wc -l < "$DISPATCH_LOG")
[[ $second == 0 && $dispatches == 1 && $(jq -er .run_id "$state/session.json") == "$id" ]]
reuse=yes
result=pass
