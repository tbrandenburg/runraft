# RCA: runner start and anonymous relay reachability

Status: ongoing; underlying network failure mechanism not yet established.

## Timeline and verified evidence

1. Initial Actions runs returned startup_failure and zero jobs. GitHub publicly
   acknowledged queueing/execution disruptions on December 7 at 19:29 UTC.
2. After mitigation, the controller ran, installed Task and Ansible, and
   passed five unit tests. Built-in token dispatched the target and cleanup
   succeeded. Controller run: https://github.com/tbrandenburg/runraft/actions/runs/47900969224
3. First target run ended before job allocation. The dynamic timeout was
   simplified in commit 046748f4b2923e1071734e3eca156734b3b2f665. It is not
   proven that the timeout expression caused the original failure.
4. Target then acquired a VM and failed at Bore connection to port 7835.
   https://github.com/tbrandenburg/runraft/actions/runs/47906315644
5. Serveo fallback added; both port 443 and port 22 handshakes failed.
   Local OpenSSH handshake succeeded; all six unit tests passed.
   https://github.com/tbrandenburg/runraft/actions/runs/47907104869
   https://github.com/tbrandenburg/runraft/actions/runs/47907104612

## Fault tree

- Scheduling/control plane: previous incident; now demonstrably working.
- Target bootstrap: OpenSSH handshake passed; authentication and remote
  execution still need independent verification.
- Network DNS/TCP/SSH handshake: currently suspect; explicit address-family
  and protocol probes needed.
- Relay authentication and alias allocation: not reached on Serveo in the
  failed smoke run, so cannot diagnose credentials or forward requests yet.
- Client discovery/artifact retrieval during target execution: unverified.
- Ansible and file-transfer semantics: not reached.

## Competing hypotheses

H1 Relay is unavailable or overloaded. Bore issue 182 documents identical
symptoms in Feb 2026; maintainer suspected network-provider blocklisting.
H2 GitHub-hosted egress path or upstream network filters the destination/protocol.
H3 DNS or IPv6 routing failure (not isolated by original SSH keyscan).
H4 Provider handshake/behavior mismatch. Must collect protocol-specific evidence.
H5 Two unrelated relay failures, rather than a single common network root cause.

No hypothesis is confirmed solely by two failed relays. Do not equate timeouts
with provider bans, and do not attempt to bypass deliberate platform policies.

## Corrective action and experiments

- Run bounded DNS/TCP/SSH-banner and TLS control probes on independent runners.
- Independently test Iroh with verified binaries and end-to-end OpenSSH.
- Record failures at exact stage, including machine isolation, metadata exchange,
  native authentication, sudo, file transfer, and Ansible.
- Only promote a transport after cross-runner success, repeatability, cleanup,
  and review of security, acceptable use and provider limits.
- Leave current production-like defaults unchanged during the Iroh spike.

Source: https://github.com/ekzhang/bore/issues/182
