#!/usr/bin/env bash
# Executed on a fresh, disposable Ubuntu x86_64 RunRaft VM.
set -euo pipefail
umask 077
root="$HOME/.runraft-agent-example"
test "$(uname -m)" = x86_64
mkdir -m 700 "$root"
mkdir -m 700 "$root/bin" "$root/data" "$root/config" "$root/state" "$root/cache"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL --retry 2 --max-time 180 \
  https://github.com/tbrandenburg/credenvoy/releases/download/v0.2.0/credenvoy.py \
  -o "$root/bin/credenvoy.py"
printf '%s  %s\n' a9fc0612808b3e67be9481d2bc62e0827a6afac9a9e291124bf25976c2281b6a "$root/bin/credenvoy.py" | sha256sum --check --status
curl -fsSL --retry 2 --max-time 180 \
  https://github.com/anomalyco/opencode/releases/download/v2.4.6/opencode-linux-x64-baseline.tar.gz \
  -o "$tmp/opencode.tar.gz"
printf '%s  %s\n' fea03236fe825c9fcdebe879dc227d88031580656769fb38742ccdd7cce90fa9 "$tmp/opencode.tar.gz" | sha256sum --check --status
tar -xzf "$tmp/opencode.tar.gz" -C "$tmp"
install -m 700 "$tmp/opencode" "$root/bin/opencode"
version=$("$root/bin/opencode" --version)
case "$version" in 2.4.6|v2.4.6|"opencode 2.4.6"|"opencode v2.4.6") ;; *) echo "Unexpected OpenCode version" >&2; exit 1 ;; esac
printf "%s\n" "$version"
python3 "$root/bin/credenvoy.py" --help >/dev/null
echo "TOOLS_PASS: verified Credenvoy and OpenCode release assets"
