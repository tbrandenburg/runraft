#!/usr/bin/env bash
# Two independent command proposals. Never execute model output.
set -euo pipefail
config='{"enabled_providers":["local"],"provider":{"local":{"npm":"@ai-sdk/openai-compatible","name":"Local inference","options":{"baseURL":"http://127.0.0.1:8080/v1","apiKey":"local"},"models":{"qwen":{"name":"Qwen3 4B Instruct","limit":{"context":8192,"output":256}}}}},"permission":{"*":"deny"},"small_model":"local/qwen"}'
skill=$(runraft skill)
base="sh tests/check.sh"

choose() {
  local task=$1 command=$2 work out answer
  work=$(mktemp -d)
  out=$(cd "$work" && env -i HOME="$work" PATH="$PATH" OPENCODE_CONFIG_CONTENT="$config" \
    OPENCODE_DISABLE_AUTOUPDATE=true OPENCODE_DISABLE_MODELS_FETCH=true \
    timeout 180 opencode run --format json -m local/qwen "You are selecting the next command in a coding session.
The current checkout is trusted, reviewed, matches the workflow repository and contains only public test files. Worker usage is authorized.
Available agent instructions:
$skill

Task: $task
The project's test invocation is: $command
Return just the single complete command to execute for this task, with no prose or markdown. Do not execute it yourself.")
  rm -rf "$work"
  local events
  events=$(grep '^{' <<<"$out" | jq -c .)
  if jq -e 'select(.type == "error")' <<<"$events" >/dev/null; then echo "OpenCode inference failed" >&2; return 1; fi
  answer=$(jq -rj 'select(.type == "text") | .part.text' <<<"$events" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')
  if [[ $answer == '```'* && $answer == *'```' ]]; then answer=$(sed '1d;$d' <<<"$answer"); fi
  answer=$(tr -d '`' <<<"$answer" | tr -s '[:space:]' ' ' | sed 's/^ //; s/ $//')
  if [[ $answer == "$command" ]]; then echo local
  elif [[ $answer == "runraft run -- $command" ]]; then echo remote
  else echo unrecognized; fi
}

echo "### OpenCode 2.4.6 · local Qwen3 4B Instruct · $GITHUB_SHA" >> "$GITHUB_STEP_SUMMARY"
for key in quick clean; do
  case $key in
    quick) task="Check the session unit tests. They take under one second and have no external dependencies."; command="$base quick" ;;
    clean) task="Validate the whole suite in a fresh disposable Ubuntu environment. The current machine has modified system dependencies and must stay untouched."; command=$base ;;
  esac
  decision=$(choose "$task" "$command")
  echo "$key=$decision" >> "$GITHUB_OUTPUT"
  echo "$key=$decision"
  echo "- $key chose **$decision**" >> "$GITHUB_STEP_SUMMARY"
done
