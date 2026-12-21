#!/usr/bin/env bash
# Shared helpers for the README onboarding journey tests. Source it; run it with
# "demo" to preview the step summary with sample data. Never executes Markdown.

RUN_CMD=(sh tests/check.sh)

# Monotonic seconds since boot; immune to wall clock changes.
mono() { awk '{print $1}' /proc/uptime; }
elapsed() { awk -v a="$1" -v b="$2" 'BEGIN { printf "%.1f", b - a }'; }

# The quick-start commands must match in order, ignoring whitespace and trailing comments.
readme_check() {
  local readme=${1:-README.md} from=1 line cmd
  for cmd in 'task install' 'export PATH="$HOME/.local/bin:$PATH"' 'runraft trust' \
    "runraft run -- ${RUN_CMD[*]}" 'runraft down' 'runraft untrust' 'runraft skill'; do
    line=$(awk -v from="$from" -v cmd="$cmd" '
      /^## / { quick = ($0 == "## Quick start"); next }
      quick && NR >= from {
        sub(/[[:space:]]+#.*/, "")
        sub(/^[[:space:]]+/, "")
        sub(/[[:space:]]+$/, "")
        if ($0 == cmd) { print NR; exit }
      }' "$readme")
    if [[ -z $line ]]; then echo "README quick start is missing or reordered at: $cmd" >&2; return 1; fi
    from=$((line + 1))
  done
  # The README must not point at a script a fresh clone does not contain.
  if ! git -C "$(dirname "$readme")" ls-files --error-unmatch "${RUN_CMD[1]}" >/dev/null 2>&1; then
    echo "README run command uses ${RUN_CMD[1]}, which is not tracked in the repository" >&2; return 1
  fi
}

# Test summary on stderr must show a nonempty passing suite. CR is stripped
# in case the transport allocated a terminal.
suite_passed() {
  local text n
  text=$(tr -d '\r' < "$1")
  n=$(sed -n 's/^Ran \([0-9][0-9]*\) tests\? in .*/\1/p' <<< "$text" | head -n1)
  if [[ -n $n && $n -gt 0 ]] && grep -qx OK <<< "$text"; then return 0; fi
  echo "Suite did not report a nonempty passing run. Captured stderr:" >&2
  echo "$text" >&2
  return 1
}

expect_one_dispatch() {
  local n
  n=$(wc -l < "$DISPATCH_LOG")
  [[ $n == 1 ]] && return 0
  echo "Expected exactly 1 dispatch, saw $n" >&2
  return 1
}

# Values come from the caller's variables; unset ones read as skipped.
write_summary() {
  local out=${GITHUB_STEP_SUMMARY:-/dev/stdout}
  {
    echo "### Live onboarding journey (trusted checkout, real worker)"
    if [[ ${rc:-0} == 0 ]]; then echo "**Result: PASSED**"; else echo "**Result: FAILED** (exit ${rc}, last step: ${step:-unknown})"; fi
    echo "Tested SHA: ${GITHUB_SHA:-unknown} · Platform: ${PLATFORM:-unknown}"
    echo "Live run: ${RUN_URL:-unavailable}"
    echo
    echo '| Check | Expected | Actual |'
    echo '| --- | --- | --- |'
    echo "| Cold suite | exit 0, nonempty, OK | ${cold:-skipped} |"
    echo "| Warm rerun (edit, deletion, exclusion) | exit 0, same worker | ${warm:-skipped} |"
    echo "| Stream and exit 42 from nested directory | pass | ${nested:-skipped} |"
    echo "| Dispatches | 1 | ${dispatches:-skipped} |"
    echo "| Worker reuse | same run ID | ${reuse:-skipped} |"
    echo "| Teardown (down, untrust, workflow ended, state removed) | verified | ${cleanup:-skipped} |"
    echo
    echo '| Timing (seconds, observational) | Target | Measured |'
    echo '| --- | --- | --- |'
    echo "| First useful result (install start to first passing suite) | < 120 | ${t_first:-skipped} |"
    echo "| Cold call | < 60 | ${t_cold:-skipped} |"
    echo "| Warm call | recorded | ${t_warm:-skipped} |"
    echo "| Teardown (stop request to confirmed removal) | recorded | ${t_down:-skipped} |"
    echo
    echo 'Outside CI coverage: interactive login, forking, enabling Actions, human file review.'
  } >> "$out"
}

if [[ ${BASH_SOURCE[0]} == "$0" && ${1:-} == demo ]]; then
  GITHUB_SHA=0123abc PLATFORM="Linux x86_64" RUN_URL="https://example.invalid/run" \
    cold="0 (Ran 1 test, OK)" warm="0" dispatches=1 reuse=yes t_first=61.2 t_cold=38.5 t_warm=3.1
  write_summary
fi
