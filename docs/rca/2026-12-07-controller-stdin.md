# RCA — Ansible aborts after Iroh recovery

Status: corrective patch committed; live regression validation pending.
Incident: 2026-12-07, 21:20:12 UTC
Affected revision: 70493ac3496377f682b0aa7795a894c27cfd9900
Evidence: https://github.com/tbrandenburg/runraft/actions/runs/47921158373

## Impact

First lifecycle failed after transport restart; second and third lifecycle
and concurrent-session isolation tests skipped. Cleanup passed. Release
blocked. No evidence of unauthorized access or disclosure.

## Timeline (UTC)

- 21:18:22: target ready.
- 21:18:36–52: Ansible ping/command and multiplexing succeeded.
- 21:18:53–58: wrong key/host key rejected; PTY allowed; forwarding denied.
- 21:18:58: private file-mode enforcement passed.
- 21:19:00: authenticated SSH readiness confirmed again.
- 21:20:11: readiness confirmed after deliberate Iroh process failure.
- 21:20:12: Ansible aborted: nonblocking file handles detected: stdin.
- 21:20:32: target termination confirmed; local state removed.

## Causal analysis

The immediate cause is controller fd 0 having O_NONBLOCK set at Ansible
startup. Ansible checks standard streams before connecting. The remote
SSH probe already passed; this was not a remote authentication failure
or evidence that forwarding restrictions broke Ansible.

Linux file status flags belong to the open file description, shared by
inherited descriptors. A child setting O_NONBLOCK can affect its parent
and later children. OpenSSH's client loop uses nonblocking I/O and normally
restores flags on orderly exit. Interrupted sessions or unusual exit paths
can leave shared flags modified. The test deliberately interrupts an
authenticated SSH stream while several noninteractive SSH commands
inherit the shell's standard input. Readiness probes did the same.

Reproduced the underlying mechanism locally with a synthetic child:
a pipe is blocking, the child calls os.set_blocking(0, False) and exits
255, and the parent sees nonblocking mode. Giving the child a separately
opened /dev/null leaves the parent pipe blocking. This reproduces the
mechanism, not the exact OpenSSH/timeout/Iroh path on the failed runner.
No before/after descriptor tracing was present in that run; the precise
process and exit path responsible for the original flag change remain
unconfirmed. The evidence supports shared-descriptor contamination as
the leading causal hypothesis, not a proven Iroh defect.

Sources:
- OpenSSH client loop (signal and nonblocking restoration):
  https://fuchsia.googlesource.com/third_party/openssh-portable/+/d4f4cdd681ab6408a98419f398b75a55497ed324/clientloop.c
- Ansible CLI blocking-IO check:
  https://fossies.org/linux/ansible/lib/ansible/cli/__init__.py

## Corrective and preventive actions

1. Readiness probes use ssh -n with independent /dev/null stdin/stdout
   and a private stderr pipe. Control-master cleanup also isolates stdin.
2. Noninteractive integration and cross-session SSH calls use -n;
   the intentional disconnect and recovery poll isolate stdin and capture
   diagnostic output locally. Preserve normal task ssh and task exec
   stdin behavior; do not globally configure StdinNull.
3. Add a deterministic descriptor-sharing regression test that demonstrates
   contamination and confirms the real probe subprocess arguments prevent it.
4. Add blocking-state assertions for stdin/stdout/stderr before fault
   injection, after it, after recovery, and before Ansible. No blind flag
   reset, no suppression of Ansible checks, no command replay.
5. Verify piped input through public task exec and retain TTY, SFTP, auth,
   forwarding, private-state, recovery and cross-session test gates.

## Verification criteria

Pass unit tests, native smoke, three complete cross-runner lifecycles
including post-fault Ansible, two-session mutual key rejection, and the
15-minute endurance test on the exact new revision. Record actual
FD_CHECK values and results. Do not publish until gates are green.

## Follow-up evidence and corrective action (revision 2)

The first corrective revision did not eliminate the failure.
[Run 47922556335](https://github.com/tbrandenburg/runraft/actions/runs/47922556335)
still failed with nonblocking stdin immediately after the descriptor
check before Ansible. That revision's check used a heredoc, so it
measured a replacement stdin rather than the inherited one; the
apparently healthy stdin measurement was invalid.

[Run 47922590533](https://github.com/tbrandenburg/runraft/actions/runs/47922590533)
corrected the measurement using python -c with inherited streams:
before security tests [True, True, True], after forwarding tests
[False, True, True]. Both SSH denial tests succeeded. This establishes
that contamination occurs before the transport restart, within the
security-test sequence. The exact offending subprocess is not proven.
In particular, ssh -W intentionally connects standard input/output to
a direct-tcpip channel, so -n alone is not a sufficient guarantee of
descriptor isolation. The other denied SSH tests also inherited stdin.

Corrective revision 2 explicitly redirects stdin from a separately
opened /dev/null on all no-input test SSH, SCP, Ansible and soak calls,
including the denied direct and remote forwarding paths. Output from
negative controls and SCP is captured in private scratch files. The
test asserts the *actual inherited* blocking flags after each security
check, transfer, recovery stage and final cleanup. Piped task exec
still passes real input; interactive behavior and access restrictions
are unchanged. This corrects the test harness and internal probe paths,
not a demonstrated upstream transport defect. Native callers of ssh
remain responsible for their own I/O behavior.

Endurance is automatically triggered for test changes, ensuring the
exact corrected revision has an endurance run. Closure remains
conditional on the new live test results.
