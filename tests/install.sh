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
cp main.go run.go skill.go go.mod Taskfile.yml "$repo/"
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
# The installed binary must provide the exact skill without its source or Python.
mv "$repo/skills/runraft/SKILL.md" expected
PATH="$HOME/.local/bin" runraft skill > actual
cmp expected actual
[[ $(head -n 1 actual) == --- ]]
grep -qx 'name: runraft' actual
grep -q '^description: .' actual
if runraft skill install unknown; then exit 1; fi
for agent in codex claude opencode; do
  case "$agent" in
    codex) base=.agents; runraft skill install ;;
    claude) base=.claude ;;
    opencode) base=.config/opencode ;;
  esac
  dir="$HOME/$base/skills/runraft"
  file="$dir/SKILL.md"
  runraft skill install "$agent"
  runraft skill install "$agent"
  cmp expected "$file"
  echo custom >> "$file"
  if runraft skill install "$agent"; then exit 1; fi
  if runraft skill uninstall "$agent"; then exit 1; fi
  [[ $(tail -n1 "$file") == custom ]]
  cp expected "$file"
  touch "$dir/keep"
  runraft skill uninstall "$agent"
  runraft skill uninstall "$agent"
  [[ ! -e "$file" && -e "$dir/keep" ]]
  ln -s "$CALLER/expected" "$file"
  if runraft skill install "$agent"; then exit 1; fi
  if runraft skill uninstall "$agent"; then exit 1; fi
  [[ -L "$file" ]]
  cmp expected actual
  echo "PASS: $agent installation, reinstall, conflict preservation and uninstall"
  if [[ -n ${GITHUB_OUTPUT:-} ]]; then echo "$agent=passed" >> "$GITHUB_OUTPUT"; fi
done
cd "$repo"
task uninstall
task uninstall
[[ ! -L "$link" && ! -e "$link" && ! -e .runraft-cli ]]
