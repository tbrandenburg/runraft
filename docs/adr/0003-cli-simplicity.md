# ADR 0003 — Six public Task targets

Status: accepted; live regression tests pending.
Date: 2026-12-07

Expose only up, ssh, exec, inventory, status and down in the default help.
Keep prior helper targets callable for backward compatibility. Avoid a new
custom CLI binary and keep native OpenSSH/Ansible integration. Up resumes the
existing session rather than dispatching twice, and down/status are safe
when no session exists. Explicit down/up is required after expiry. Never
automatically replay remote commands or extend an existing lifetime.

Go Task 3.44+ supports CLI_ARGS_LIST; shellQuote preserves individual
arguments through the local shell. Inventory stdout must contain only the
path. Legacy Ansible wrappers must fail if inventory generation fails.

Acceptance: six visible targets, no-state status/down, existing-session up
without dispatch, literal remote argument handling, ordinary Ansible using
task inventory, and repeated cross-runner lifecycle/security/recovery tests.

## Regression test correction

An earlier repeatability run (47910684659) reached authenticated SSH and
remote uname but failed immediately at the old machine-ID assertion. Cloud
image IDs need not be unique, and the failed assertion did not print the IDs,
so the exact comparison result is not known. Use two independent random
filesystem markers instead. Verify the target marker persists across repeated
up and transport restart; verify each runner cannot see the other's marker.
