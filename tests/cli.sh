#!/usr/bin/env bash
# No network or provisioning required: verify the discoverable command surface.
set -euo pipefail
expected=$(printf '%s\n' down exec inventory ssh status up)
actual=$(task --list --silent | LC_ALL=C sort)
if [[ "$actual" != "$expected" ]]; then
  printf 'Unexpected public targets:\n%s\n' "$actual" >&2
  exit 1
fi
echo "CLI_PASS: exactly six discoverable targets"
