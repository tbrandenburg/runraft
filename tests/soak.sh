#!/usr/bin/env bash
# Measure a continuous SSH stream and independent fresh sessions, without replay.
# Usage: soak.sh --minutes N --output DIR
set -euo pipefail
usage() { echo "usage: soak.sh --minutes 1..345 --output DIR" >&2; exit 2; }
[[ $# == 4 && $1 == --minutes && $3 == --output ]] || usage
minutes=$2 out=$4
[[ $minutes =~ ^[0-9]+$ ]] && (( 10#$minutes >= 1 && 10#$minutes <= 345 )) || usage
mkdir -p "$out"
duration=$(( 10#$minutes * 60 ))
ticks=$(( duration / 5 ))
ssh_cmd=(ssh -n -F .runraft/instances/runraft/ssh_config runraft)
remote="i=0; while [ \$i -lt $ticks ]; do echo \$i; sleep 5; i=\$((i+1)); done; echo COMPLETE"
samples="$out/samples.jsonl"
: > "$samples"
result=failure stream_pass=false
pid=
start=$SECONDS

finish() {
  if [[ -n $pid ]] && kill -0 "$pid" 2>/dev/null; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  jq -s --argjson requested "$duration" --argjson elapsed $(( SECONDS - start )) \
    --argjson stream "$stream_pass" --arg result "$result" '
    ([.[] | select(.ok) | .seconds] | sort) as $ok
    | {requested_seconds: $requested, fresh_connections: ., stream_pass: $stream, result: $result, elapsed_seconds: $elapsed}
    + (if ($ok | length) > 0 then {median_connect_seconds: ($ok | if length % 2 == 1 then .[length / 2 | floor] else (.[length / 2 - 1] + .[length / 2]) / 2 end), max_connect_seconds: $ok[-1]} else {} end)' \
    "$samples" > "$out/summary.json"
  cat "$out/summary.json"
}
trap finish EXIT

"${ssh_cmd[@]}" "$remote" </dev/null >"$out/stream.txt" 2>"$out/stream-stderr.txt" &
pid=$!
deadline=$(( SECONDS + duration + 60 ))
next_probe=$SECONDS
while kill -0 "$pid" 2>/dev/null; do
  (( SECONDS < deadline )) || { echo "continuous stream exceeded its deadline" >&2; exit 1; }
  if (( SECONDS >= next_probe )); then
    t0=$(date +%s.%N)
    ok=true error=
    timeout 35 "${ssh_cmd[@]}" true </dev/null >/dev/null 2>"$out/probe.err" || { ok=false; error=$([[ $? == 124 ]] && echo timeout || tail -c 500 "$out/probe.err"); }
    sample=$(jq -cn --argjson s "$(awk -v a="$t0" -v b="$(date +%s.%N)" 'BEGIN { printf "%.3f", b - a }')" \
      --argjson ok "$ok" --arg error "$error" '{seconds: $s, ok: $ok} + (if $ok then {} else {error: $error} end)')
    echo "$sample" >> "$samples"
    echo "Fresh SSH sample: $sample"
    next_probe=$(( SECONDS + 15 ))
  fi
  sleep 1
done
code=0
wait "$pid" || code=$?
pid=
(( code == 0 )) || { echo "continuous SSH stream failed with $code" >&2; exit 1; }
expected=$({ seq 0 $(( ticks - 1 )); echo COMPLETE; })
[[ $(cat "$out/stream.txt") == "$expected" ]] || { echo "missing or out-of-order stream messages" >&2; exit 1; }
stream_pass=true
[[ -s $samples ]] && [[ $(jq -s 'all(.[]; .ok)' "$samples") == true ]] || { echo "one or more fresh SSH connections failed" >&2; exit 1; }
result=success
