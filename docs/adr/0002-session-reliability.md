# ADR 0002 — Bounded recovery with stable session identity

Status: accepted for MVP; long-duration reliability remains unverified.
Date: 2026-12-07

## Decision

A session belongs to one target VM and one controller SSH key. Iroh's identity
is persisted only within that VM's private temporary directory. If its process
dies, a supervisor attempts up to three restarts, checking that the published
identity remains unchanged. If identity cannot be preserved, or OpenSSH dies,
end the session. Do not silently replace the VM, change trust, or replay
arbitrary remote commands. An existing SSH stream may be lost during recovery.

Retry transient transport downloads and read-only GitHub operations within
bounded budgets. Do not blindly retry workflow dispatch after a lost response:
it may already have succeeded. Persist the session ID before dispatch, and
allow `task resume` to rediscover the run, download metadata and re-probe SSH.
Once pinned, endpoint metadata must not change. Reject target workflow replays.
Only mark the inventory ready after an authenticated SSH probe. A successful
`task down` requires observed workflow termination.

## Acceptance evidence

- Unit suite: 13 tests passed, including metadata immutability, replay rejection,
  bounded reads, integrity checks and readiness timeout handling.
  https://github.com/tbrandenburg/runraft/actions/runs/47910684603
- Native SSH smoke test with persisted Iroh identity passed.
  https://github.com/tbrandenburg/runraft/actions/runs/47910465747
- First hardened integration cycle passed: native SSH, sudo, Ansible, duplicate
  session rejection, wrong public key and wrong host key rejection, resume,
  1 MiB SCP/SFTP round trip, intentional Iroh process termination, same-VM
  reconnection with unchanged endpoint metadata, Ansible after recovery and
  target cleanup. Integration workflow includes a second sequential lifecycle:
  https://github.com/tbrandenburg/runraft/actions/runs/47910465745
- One-minute continuous SSH endurance baseline passed. Four independent fresh
  connections succeeded (1.142, 1.373, 1.335, 1.085 seconds); median 1.2385 seconds.
  All stream messages arrived in sequence. Target cancellation also passed.
  https://github.com/tbrandenburg/runraft/actions/runs/47910684372

## Remaining gates

The tests demonstrate process-crash recovery, not arbitrary relay failures or
uninterrupted in-flight commands. Longer endurance (up to 345 minutes via
manual workflow), repeatability across different network regions, and real
macOS/ARM64 controllers remain separate gates. The six-hour job maximum and
third-party relay availability cannot be guaranteed. No claim of production SLA.
