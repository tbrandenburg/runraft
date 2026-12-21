---
name: runraft
description: Use RunRaft to run slow builds, integration tests, or Linux-only checks on a disposable Ubuntu worker from a trusted checkout. Reuse it for reruns after local fixes.
---

# RunRaft

Use remote compute proactively when Linux, isolation, or freeing local resources
helps the task. Keep edits, searches, quick checks and tasks requiring local
credentials on the user's machine. Account for startup time and Actions usage.

## Before sending files

- Use only for authorized work on the software project associated with the
  controller's GitHub Actions repository. Both GitHub origins must match.
- The user must have trusted this checkout. Never grant trust on their behalf,
  change origins to pass a check, or send secrets. If trust is missing, tell
  the user to review the project (tracked and untracked files, `.runraftignore`)
  and run `runraft trust` themselves; `runraft untrust` revokes it. Never run
  either yourself. Continue locally when practical.
- Sync includes local edits and eligible untracked files. Check exclusions
  including `.runraftignore` before sending sensitive projects. Filename
  filters cannot catch every secret.

## Run and iterate

Start in the desired project directory. Choose where to run each command
separately. A trusted checkout makes remote execution possible, not mandatory.

For a suite that needs a clean Ubuntu environment, use the remote worker:

```sh
runraft run -- python3 -m unittest discover -s tests
```

For a quick unit check with everything available locally, run the project's
command directly. Starting a worker would take longer than the check.

```sh
python3 -m unittest tests.test_parser
```

Use the project's actual test command. Keep it unchanged for local checks.
Only prefix it with `runraft run --` when remote execution helps. The first remote call can
start a worker. Later calls sync changes and reuse the session. Use
`runraft run --name worker -- make test` for a deliberately separate worker.
Use a shell explicitly for remote pipelines.

Read stdout, stderr and the exit status. Fix source locally and rerun. Files
created on the worker do not sync back. Report what actually ran and any
failures. After a lost connection, check `runraft status` before retrying,
especially for commands with side effects.

Use `runraft down` for the default worker or `runraft --name worker down`
for a named one when finished and no other work depends on it. Do not stop
another session's worker.
