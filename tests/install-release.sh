#!/usr/bin/env bash
# Go-free install: verified release binary via gh; failures install nothing.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
GOCACHE=$(go env GOCACHE)
export HOME="$tmp/home" GOCACHE
link="$HOME/.local/bin/runraft"
repo="$tmp/checkout"
mkdir -p "$repo/scripts" "$HOME" "$tmp/bin" "$tmp/assets"
cp main.go run.go transport.go e2e.go go.mod "$repo/"
cp -R internal skills "$repo/"
cp scripts/install.sh "$repo/scripts/"
git -C "$repo" init -q
git -C "$repo" remote add origin git@github.com:example/fork.git
CGO_ENABLED=0 go build -o "$tmp/assets/runraft_linux_amd64" .
(cd "$tmp/assets" && sha256sum runraft_linux_amd64 > runraft_linux_amd64.sha256)
# Fake gh: records the repo, serves assets only for repos listed in GH_HAVE.
cat > "$tmp/bin/gh" <<'SH'
#!/usr/bin/env bash
[[ $1 == release && $2 == download && $3 == --repo && $5 == --pattern && $7 == --dir ]] || exit 99
echo "$4" >> "$GH_LOG"
[[ " $GH_HAVE " == *" $4 "* ]] || exit 1
cp "$GH_ASSETS"/runraft_linux_amd64* "$8"/
SH
chmod +x "$tmp/bin/gh"
for tool in bash git sed mktemp rm mv cp chmod dirname readlink mkdir ln sha256sum cat; do
  ln -s "$(command -v "$tool")" "$tmp/bin/$tool"
done
export GH_LOG="$tmp/gh.log" GH_ASSETS="$tmp/assets"
install() { (cd "$repo" && PATH="$tmp/bin" bash scripts/install.sh install); }
nothing() { [[ ! -e "$link" && ! -e "$repo/.runraft-cli" && ! -e "$repo/.runraft-cli.new" ]]; }

# no assets anywhere
if GH_HAVE='' install 2>"$tmp/err"; then exit 1; fi
grep -q 'No release binary found (tried: example/fork tbrandenburg/runraft)' "$tmp/err"
nothing
# corrupted checksum
cp -R "$tmp/assets" "$tmp/good"
sed -i 's/^./0/; s/^00/ff/' "$tmp/assets/runraft_linux_amd64.sha256"
if GH_HAVE=example/fork install 2>"$tmp/err"; then exit 1; fi
grep -q 'Checksum verification failed' "$tmp/err"
nothing
# fork has no release: upstream is used
GH_ASSETS="$tmp/good" GH_HAVE=tbrandenburg/runraft install >"$tmp/out"
grep -q 'Using release binary from tbrandenburg/runraft' "$tmp/out"
[[ $(readlink "$link") == "$repo/.runraft-cli" ]]
"$link" --help >/dev/null
# uninstall
(cd "$repo" && PATH="$tmp/bin" bash scripts/install.sh uninstall)
nothing
# Go present: source build, no gh call
: > "$GH_LOG"
(cd "$repo" && PATH="$tmp/bin:$(dirname "$(command -v go)")" bash scripts/install.sh install)
[[ ! -s "$GH_LOG" ]]
"$link" --help >/dev/null
(cd "$repo" && PATH="$tmp/bin" bash scripts/install.sh uninstall)
nothing
echo 'PASS: release install verified, failures leave nothing, source build intact'
