#!/usr/bin/env bash
# Render the trusted DAG template with an explicit, nonsecret environment.
# Usage: render-dag.sh            (writes agents.yaml into $RUNRAFT_AGENT_OUTPUT)
#        render-dag.sh TEMPLATE DIR  (prints the rendered template to stdout)
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
names=(HOME PATH RUNRAFT_AGENT_OUTPUT RUNRAFT_AGENT_MODE RUNRAFT_AGENT_BASE RUNRAFT_AGENT_MODEL)

# JSON string quoting is valid YAML. Reject expression metacharacters
# because Dagu evaluates env and working_dir values after YAML parsing.
literal() {
  case $1 in
    *'$'* | *'`'* | *'\'* | *$'\n'* | *$'\r'*) echo "Unsupported expression character in DAG setting" >&2; return 1 ;;
  esac
  jq -n --arg v "$1" '$v'
}

render() {
  local template=$1 working_dir=$2 name line
  for name in "${names[@]}"; do
    [[ -n ${!name:-} ]] || { echo "Missing DAG execution setting" >&2; return 1; }
  done
  [[ $RUNRAFT_AGENT_MODE == synthetic || $RUNRAFT_AGENT_MODE == live ]] || { echo "Invalid execution mode" >&2; return 1; }
  [[ $RUNRAFT_AGENT_BASE =~ ^[a-f0-9]{40,64}$ ]] || { echo "Invalid source revision" >&2; return 1; }
  [[ $(grep -cx 'working_dir: \.' "$template") == 1 ]] || { echo "DAG template working_dir marker missing or duplicated" >&2; return 1; }
  local settings
  settings="working_dir: $(literal "$working_dir")"$'\n'"env:"
  for name in "${names[@]}"; do settings+=$'\n'"  $name: $(literal "${!name}")"; done
  while IFS= read -r line || [[ -n $line ]]; do
    if [[ $line == 'working_dir: .' ]]; then printf '%s\n' "$settings"; else printf '%s\n' "$line"; fi
  done < "$template"
}

if (( $# == 2 )); then render "$1" "$2"; exit; fi

umask 077
out=${RUNRAFT_AGENT_OUTPUT:-}
[[ $out == /* && ! -L $out && -d $out ]] || { echo "Expected private absolute result directory" >&2; exit 1; }
[[ -O $out && $(( 8#$(stat -c %a "$out") & 8#77 )) == 0 ]] || { echo "Unsafe result directory" >&2; exit 1; }
target=$out/agents.yaml
set -o noclobber
render "$here/agents.yaml" "$here" > "$target"
echo "$target"
