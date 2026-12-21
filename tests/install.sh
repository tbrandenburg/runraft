#!/usr/bin/env bash
set -euo pipefail

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GOCACHE="$(go env GOCACHE)"
export HOME="$tmp/test home"
export GIT_CONFIG_GLOBAL="$tmp/gitconfig"
source "$(dirname "$0")/onboarding.sh"
readme_check README.md
export PATH="$HOME/.local/bin:$(dirname "$(command -v go)"):$(dirname "$(command -v task)"):/usr/local/bin:/usr/bin:/bin"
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
# Missing Go must be explained at the build step and leave nothing behind.
mkdir "$tmp/nogo"
for tool in dirname readlink mkdir ln rm; do ln -s "$(command -v "$tool")" "$tmp/nogo/$tool"; done
if PATH="$tmp/nogo" "$(command -v bash)" scripts/install.sh install 2>"$tmp/nogo.err"; then exit 1; fi
grep -q 'Go 1.25+ is required' "$tmp/nogo.err"
[[ ! -e "$link" && ! -e .runraft-cli ]]
task install
task install
# A PATH without the install directory gets the fix in the installer output.
PATH="$tmp/nogo:$(dirname "$(command -v go)"):$(dirname "$(command -v task)")" "$(command -v bash)" scripts/install.sh install 2>"$tmp/path.err"
grep -qF 'export PATH=' "$tmp/path.err"
cd "$CALLER"
[[ $(command -v runraft) == "$link" ]]
[[ $(runraft status) == ready ]]
code=0
runraft --name web exec -- echo 'a b' '' '*' --flag <<< 'input' >out 2>err || code=$?
[[ $code == 42 && $(cat out) == input && $(cat err) == diagnostic ]]
echo 'CLI verified outside checkout: stdin/stdout/stderr, arguments and exit 42'
# Trust commands run from the installed CLI, in a subdirectory, without a worker or Python.
for dir in "$repo" "$CALLER"; do
  git init -q "$dir"
  git -C "$dir" remote add origin https://github.com/example/demo.git
done
mkdir -p "$CALLER/sub dir"
[[ -z $(git config --global --get-all runraft.trustedRoot) ]]
(cd "$CALLER/sub dir" && PATH="$tmp/nogo:$(dirname "$(command -v git)")" "$link" trust) > trusted
grep -qF "$(cd "$CALLER" && pwd -P)" trusted
[[ $(git config --global --get-all runraft.trustedRoot) == "$(cd "$CALLER" && pwd -P)" ]]
(cd "$CALLER/sub dir" && "$link" untrust) > revoked
grep -q 'not erased' revoked
[[ -z $(git config --global --get-all runraft.trustedRoot) ]]
# Git missing is reported as such, not as a non-Git folder.
if PATH="$tmp/nogo" "$link" untrust 2> nogit; then exit 1; fi
grep -q 'install Git' nogit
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
