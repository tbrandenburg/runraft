#!/usr/bin/env bash
# Linux x86_64 controller installer. Destination must be a private directory.
set -euo pipefail
umask 077
test "$(uname -s)-$(uname -m)" = Linux-x86_64
dest="$1"
mkdir -p -m 700 "$dest"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL --retry 2 --max-time 180 \
  https://github.com/dagucloud/dagu/releases/download/v2.28.1/dagu_2.28.1_linux_amd64.tar.gz \
  -o "$tmp/dagu.tar.gz"
printf '%s  %s\n' f7139a4144a5f5c1691f1490096480fca8abc0cf8b45827ac04ab8935a7365de "$tmp/dagu.tar.gz" | sha256sum --check --status
tar -xzf "$tmp/dagu.tar.gz" -C "$tmp"
install -m 700 "$tmp/dagu" "$dest/dagu"
"$dest/dagu" version
