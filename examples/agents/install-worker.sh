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
  https://github.com/anomalyco/opencode/releases/download/v1.19.6/opencode-linux-x64-baseline.tar.gz \
  -o "$tmp/opencode.tar.gz"
printf '%s  %s\n' 8443113b3f3dfebf8b0fa91c4377e5519a62b9231732d9344a5df001e4a852b3 "$tmp/opencode.tar.gz" | sha256sum --check --status
tar -xzf "$tmp/opencode.tar.gz" -C "$tmp"
install -m 700 "$tmp/opencode" "$root/bin/opencode"
"$root/bin/opencode" --version
python3 "$root/bin/credenvoy.py" --help >/dev/null
echo "TOOLS_PASS: verified Credenvoy and OpenCode release assets"
