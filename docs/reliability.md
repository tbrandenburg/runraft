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

## Onboarding journey

The README quick start is verified in two separate layers. Markdown is never executed; `tests/onboarding.sh` only checks that the quick-start lines are present in order and match the commands the tests run.

- **Synthetic (every pull request, read-only permissions).** `tests/install.sh` and `tests/run.sh` use a temporary home, isolated Git config, a clean `PATH`, an eligible fixture outside the controller and no pre-seeded trust. They run `runraft trust`, the README test command (checked for `Ran N tests`, `OK` and exit 0) and `runraft untrust`, and confirm that missing or revoked trust causes no dispatch or transfer. No worker is provisioned.
- **Live (`integration.yml`, `tests/run-live.sh`).** From a disposable fixture with a matching origin, it installs the CLI, trusts the fixture, runs the exact README command cold (nonempty passing suite, exit 0, one dispatch), then edits a test locally, removes a synced file and reruns on the same worker (marker seen, file deleted, `.env` absent, no new dispatch). It keeps the nested-directory, stream and exit 42 checks, then runs `runraft down` and `runraft untrust` and confirms the workflow ended and local state is gone. The always-run cleanup step remains as the fallback.

Not covered by CI: interactive `gh auth login`, forking, enabling Actions on a fork, and the human review of uploaded files before `runraft trust`.

### Measured results

The live job writes a step summary with tested SHA, platform, expected versus actual results, dispatch count, worker reuse, cleanup status and elapsed seconds from a monotonic clock (`/proc/uptime`): first useful result (start of CLI installation through the first passing suite, target under 120 s), cold call (target under 60 s), warm call and teardown (stop request through confirmed removal). Timings are observational and never fail a job; functional regressions do. Skipped or failed steps are reported as such. The summary contains no secrets, environment dumps, private paths or file contents.

Run links for the change that introduced this journey (commit 02a7048; the timing table is in the live run summary):

- Final pull request run (synthetic): [RunRaft tests, pull request #14](https://github.com/tbrandenburg/runraft/actions/runs/50795925014)
- Live integration run: [cross-runner integration, successful](https://github.com/tbrandenburg/runraft/actions/runs/50795915328)

## Agent placement and worker expiry

Run **Agent placement and worker expiry** manually from a trusted branch.
It uses GitHub Actions minutes, downloads a roughly 2.5 GB model and can
start one five-minute RunRaft worker. It needs no model API key.

Two fresh OpenCode sessions receive the output of `runraft skill` and
the project test invocation. One task is a quick local check. The other
requires a disposable Ubuntu environment. OpenCode proposes commands with
tools disabled, using Qwen3 4B Instruct on the controller CPU. The model
receives no workflow token. Only recognized placement labels cross into
the job with dispatch permission. It runs fixed commands on public test
fixtures and never evaluates generated shell text.

The summary records both choices. A local quick check and a remote clean
suite are required to pass. The worker must complete successfully on its
first attempt after at least 300 seconds, before fallback cleanup. A wrong
choice fails the experiment without blocking normal PR tests.

This measures command selection given the skill. Sessions may disagree
across runs. It does not measure unaided skill discovery or demonstrate
that a particular task is faster remotely.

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

## Maintainer release

From a clean checkout of the remote default branch, after checking the
fresh-fork quick start and successful CI:

```sh
task release bump=minor   # first release: v0.1.0
task release bump=patch   # subsequent bugfix
task release bump=major   # breaking release
```

The version comes from the highest stable SemVer Git tag (or v0.0.0 if no
stable tags exist). No version file needs editing. Release requires successful
unit tests, three-lifecycle integration and endurance workflows on the exact
commit. For commits without an automatic endurance run, dispatch
`gh workflow run endurance.yml -f minutes=15` from the default branch.
The task pushes a non-forced tag and publishes a GitHub Release with generated
notes. It refuses dirty or out-of-date checkouts and refuses a second stable
tag on an already tagged commit. If tag creation succeeded but publication
failed, follow the printed recovery instruction instead of bumping again.

Only a maintainer with GitHub release and tag-push permissions can publish.

The security regression now also checks private local modes, denied forwarding, TTY access and mutual key rejection between two simultaneous independent sessions. See [security model](security.md) for scope and limitations.

Controller recovery RCA: [Nonblocking stdin after interrupted SSH](rca/2026-12-07-controller-stdin.md). The corrective regression checks descriptor isolation and preserved piped input.

The [descriptor correction integration run](https://github.com/tbrandenburg/runraft/actions/runs/47924145097) passed all three lifecycles, post-fault Ansible, every blocking-state assertion and two-session isolation. The new multi-instance regression adds five parallel targets, a combined inventory, native Ansible ping, distinct session and filesystem identity, selected cleanup and explicit bulk cleanup. The five-instance cap remains provisional until this live regression passes.
