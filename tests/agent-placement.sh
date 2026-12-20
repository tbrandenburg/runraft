#!/usr/bin/env bash
# The model supplies only placement labels. All commands are fixed here.
set -euo pipefail
state="$PWD/.runraft/instances/runraft"
project=$(mktemp -d)
trap 'rm -rf "$project"' EXIT
mkdir "$project/scripts" "$project/tests"
cp scripts/{instances,runraft}.py "$project/scripts/"
cp tests/{test_instances,test_runraft}.py "$project/tests/"
export GIT_CONFIG_GLOBAL="$RUNNER_TEMP/fixture.gitconfig"
cd "$project"
git init -q
git remote add origin "https://github.com/$GITHUB_REPOSITORY.git"
git config --global --add runraft.trustedRoot "$PWD"

echo "Expected local / remote. OpenCode selected $QUICK / $CLEAN."
if [[ $QUICK == local ]]; then
  PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s tests -p test_runraft.py
  test ! -e "$state"
  echo 'Quick check ran locally without provisioning.' >> "$GITHUB_STEP_SUMMARY"
fi

# Do not allocate a worker if no clean run was requested.
[[ $CLEAN == remote ]]
runraft --timeout 5 up
id=$(jq -er .run_id "$state/session.json")
echo "Worker [$id]($GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$id)" >> "$GITHUB_STEP_SUMMARY"
runraft run -- python3 -m unittest discover -s tests
test "$(jq -er .run_id "$state/session.json")" = "$id"
echo 'Clean suite passed on the disposable worker.' >> "$GITHUB_STEP_SUMMARY"

# Observe completion before the workflow's always-run cleanup can cancel it.
for _ in {1..42}; do
  info=$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/$id")
  if [[ $(jq -r .status <<<"$info") == completed ]]; then break; fi
  sleep 10
done
elapsed=$(jq -er 'select(.status=="completed" and .conclusion=="success" and .run_attempt==1) |
  (.updated_at | fromdateiso8601) - (.run_started_at | fromdateiso8601)' <<<"$info")
echo "Worker completed successfully after ${elapsed}s before cleanup (expected at least 300s)." | tee -a "$GITHUB_STEP_SUMMARY"
(( elapsed >= 300 ))
[[ $QUICK == local && $CLEAN == remote ]]
