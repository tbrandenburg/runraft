#!/usr/bin/env bash
set -euo pipefail

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GOCACHE="$(go env GOCACHE)"
export HOME="$tmp/test home"
export PATH="$HOME/.local/bin:$PATH"
link="$HOME/.local/bin/runraft"
repo="$tmp/controller checkout"
export CALLER="$tmp/other project"
mkdir -p "$repo/scripts" "$CALLER" "$(dirname "$link")"
cp main.go run.go go.mod Taskfile.yml "$repo/"
cp -R internal skills "$repo/"
cp scripts/install.sh "$repo/scripts/"
cat > "$repo/scripts/instances.py" <<'PY'
import os
import sys
assert os.getcwd() == os.environ["CALLER"]
if sys.argv[1:] == ["status"]:
    print("ready")
    sys.exit(0)
assert sys.argv[1:] == ["--name", "web", "exec", "--", "echo", "a b", "", "*", "--flag"]
print(input())
print("diagnostic", file=sys.stderr)
sys.exit(42)
PY

cd "$repo"
for action in install uninstall; do
  echo keep > "$link"
  if task "$action"; then exit 1; fi
  [[ $(cat "$link") == keep ]]
  rm "$link"
  ln -s "$tmp/other-target" "$link"
  if task "$action"; then exit 1; fi
  [[ $(readlink "$link") == "$tmp/other-target" ]]
  rm "$link"
done
task install
task install
cd "$CALLER"
[[ $(command -v runraft) == "$link" ]]
[[ $(runraft status) == ready ]]
code=0
runraft --name web exec -- echo 'a b' '' '*' --flag <<< 'input' >out 2>err || code=$?
[[ $code == 42 && $(cat out) == input && $(cat err) == diagnostic ]]
echo 'CLI verified outside checkout: stdin/stdout/stderr, arguments and exit 42'
# Print the embedded skill without the source, Python or a writable agent setup.
mv "$repo/skills/runraft/SKILL.md" expected
mkdir "$tmp/empty-home"
HOME="$tmp/empty-home" PATH="$tmp/empty-home" "$link" skill > actual
cmp expected actual
grep -qx 'name: runraft' actual
grep -q '^description: .' actual
if HOME="$tmp/empty-home" runraft skill install > rejected 2>/dev/null; then exit 1; fi
[[ ! -s rejected && -z $(ls -A "$tmp/empty-home") ]]
echo 'PASS: embedded skill matches source and leaves home empty'
cd "$repo"
task uninstall
task uninstall
[[ ! -L "$link" && ! -e "$link" && ! -e .runraft-cli ]]
