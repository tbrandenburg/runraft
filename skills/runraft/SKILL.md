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
  change origins to pass a check, or send secrets. If trust is missing, explain
  the requirement and continue locally when practical.
- Sync includes local edits and eligible untracked files. Check exclusions
  including `.runraftignore` before sending sensitive projects. Filename
  filters cannot catch every secret.

## Run and iterate

Run from the desired project directory. For example, in a Python project:

```sh
runraft run -- python3 -m unittest discover -s tests
```

Replace the example with the project's actual command. The first call can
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
