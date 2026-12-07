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

## Controlled experiment results

Run https://github.com/tbrandenburg/runraft/actions/runs/47908471777 completed
successfully on both jobs. Controller and target each measured:

| Service | DNS | IPv4 TCP | Protocol |
|---|---|---|---|
| api.github.com:443 | OK | OK | TLS 1.3 |
| github.com:443 | OK | OK | TLS 1.3 |
| bore.pub:7835 | OK | Timeout | Not reached |
| serveo.net:22 | OK | OK | SSH banner |
| serveo.net:443 | OK | OK | SSH banner |
| api.trycloudflare.com:443 | OK | OK | TLS 1.3 |
| region1.v2.argotunnel.com:7844 | OK | OK | Not tested beyond TCP |

For destinations with AAAA records, the sampled IPv6 route was unavailable.
This does not explain the Bore IPv4 timeouts. Serveo banner reachability is
demonstrated, so a blanket network restriction cannot explain both failures.
Its earlier Ed25519 key exchange failure remains unexplained. No broad
GitHub egress block is established. Bore's underlying provider/path cause
also remains unknown.

Iroh reached a distinct target, pinned and authenticated its OpenSSH host,
executed sudo, transferred a file in both directions, checked equality,
and returned Ansible pong. Both jobs completed. This proves native SSH over
a different data-plane architecture; not yet six-hour endurance or an SLA.
The artifact exchange worked while both jobs were active.

Corrective decision: use Iroh by default, keep conventional transports
explicitly experimental, and run the actual Taskfile nested-dispatch lifecycle.

## Resolution and residual risk

The corrective architecture was verified by full Taskfile integration run
47909258095 (success) with target 47909421565 (cancelled by the controller).
Nine unit tests and the SSH smoke test passed. Provisioning, remote command,
sudo, Ansible ping/command, SCP/SFTP and cleanup all passed. This closes the
MVP transport blocker through an independently validated replacement, not
through a confirmed repair of Bore or Serveo. The underlying causes of the
Bore timeout and earlier Serveo key-exchange failure remain unresolved;
those transports are explicitly experimental.

See https://github.com/tbrandenburg/runraft/actions/runs/47909258095.
Six-hour operation, cross-platform usability and repeated-run reliability
are not established by this short acceptance test.
