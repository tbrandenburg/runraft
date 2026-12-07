# Reliability and development

[Back to RunRaft](../README.md)

## Evidence

These links are historical successful runs, not a claim that every later
commit or session is green. The live workflow badges on the README reflect
the current workflow status.

| Test | Evidence |
| --- | --- |
| Iroh proof of concept | [Two-runner experiment](https://github.com/tbrandenburg/runraft/actions/runs/47908471777) |
| Full Taskfile-driven MVP | [Integration](https://github.com/tbrandenburg/runraft/actions/runs/47909258095) |
| Hardened recovery and two sequential lifecycles | [Integration](https://github.com/tbrandenburg/runraft/actions/runs/47910465745) |
| Continuous SSH and fresh connection baseline | [One-minute endurance](https://github.com/tbrandenburg/runraft/actions/runs/47910684372) |
| Six-command interface | [15 unit tests](https://github.com/tbrandenburg/runraft/actions/runs/47912153505); [live regression workflow](https://github.com/tbrandenburg/runraft/actions/workflows/integration.yml) |

The hardened integration exercised SSH, sudo, Ansible ping/command, wrong
SSH key and wrong host-key rejection, a 1 MiB SCP/SFTP round trip, transport
process termination and recovery on the same VM, and cleanup. It completed
two sequential lifecycles. The short endurance test observed an intact
60-second stream and four successful fresh SSH connections (median 1.24 s).
These measurements do not establish an availability SLA.

Later runs failed at the older machine-ID isolation check despite successful
remote commands. That assertion was replaced with independent random
filesystem markers. The updated regression workflow tests the actual six
commands, same-session reuse, shell argument preservation and recovery.

## Run tests

```sh
task test
```

This executes local unit tests, shell syntax checks and the six-target help
check. Run `task --list-all` to discover maintenance commands.

The [cross-runner integration workflow](../.github/workflows/integration.yml)
uses an independent controller runner and the automatically issued GitHub
token with Actions write access. It dispatches the normal remote workflow
with an eight-minute requested lifetime, executes three bounded lifecycle
tests and attempts cancellation even after a failure. No manual repository
secrets are required.

Changes to the remote workflow or bootstrap trigger a short SSH smoke test.
Unit tests also run separately. Test changes on your own fork, and open a
pull request with the relevant test evidence.

## Endurance

The [endurance workflow](../.github/workflows/endurance.yml) runs a 15-minute
baseline when the soak or release helper changes. Longer runs are opt-in:

```sh
gh workflow run endurance.yml -f minutes=15
```

Choose 1–345 minutes; the upper bound leaves setup and cleanup headroom inside
GitHub's six-hour job limit. The test consumes two runners, measures a
continuous SSH stream and independent fresh connections, publishes timing
and integrity results as an artifact, and cancels the target. Near-six-hour
reliability, cross-platform compatibility and fresh-fork usability remain
separate test gates.

## Design records

- [ADR 0001 — Transport selection](adr/0001-transport-selection.md)
- [ADR 0002 — Session reliability](adr/0002-session-reliability.md)
- [ADR 0003 — CLI simplicity](adr/0003-cli-simplicity.md)
- [RCA — Transport failures](rca/2026-12-07-transport.md)

## Contributing

Report bugs in [GitHub Issues](https://github.com/tbrandenburg/runraft/issues).
Include the failing command, workflow URL, controller platform and relevant
sanitized logs. Never attach the contents of `.runraft/` or private keys.
For changes, prefer a focused pull request with unit or integration tests
and update the relevant guide or ADR when behavior changes.
