#!/bin/sh
# The README quick-start command: run this project's Go tests, then print a
# unittest-style summary on stderr ("Ran N tests in Ns" and "OK").
set -eu
cd "$(dirname "$0")/.."
log=$(mktemp)
trap 'rm -f "$log"' EXIT
start=$(date +%s)
status=0
go test -json ./... >"$log" || status=$?
if [ "$status" -ne 0 ]; then
  jq -r 'select(.Action=="output") | .Output' "$log" >&2 || cat "$log" >&2
  echo "FAILED" >&2
  exit "$status"
fi
count=$(jq -s '[.[] | select(.Action=="pass" and .Test)] | length' "$log")
echo "Ran $count tests in $(($(date +%s) - start))s" >&2
echo OK >&2
