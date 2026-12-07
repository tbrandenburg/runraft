# ADR 0001 — Separate compute lifecycle from transport

Status: accepted architecture; new transports remain experimental until E2E proof.
Date: 2026-12-07

## Decision

Keep GitHub workflow dispatch, session IDs, ephemeral Ed25519 keys, native OpenSSH,
host-key pinning and Ansible inventory independent of networking. A transport
provides a byte stream, not necessarily a public TCP endpoint. RunRaft will not
substitute a remote shell emulation for OpenSSH. Never disable verification
to make a test pass. Keep default transport selection evidence-driven.

## Constraints / acceptance gates

- No third-party account, domain, VPS or manually configured repository secret.
  Existing GitHub authentication is required. CI uses the built-in token.
- Target is an ephemeral authorized development/integration testing VM; no
  unrelated general-purpose compute and no circumvention of platform restrictions.
- Controller private keys stay on controller. Target host public key is
  retrieved through the GitHub control plane and pinned. Relay is untrusted.
- Native SSH command, sudo, SFTP/SCP, Ansible ping and cleanup must pass on
  distinct machines. New transports may need a small automatically installed
  client executable; no manual credentials.
- Short experiments first, then repeatability and long-lived-session tests.
- Provider terms and limits take precedence over desired duration.
- No custom high-frequency API polling/data relay through GitHub artifacts,
  issues or logs. Artifacts carry only small control-plane metadata.
- No promise of a free, registration-free, six-hour availability SLA.

## Alternatives and divergent thinking

| Idea | Method | Disposition |
|---|---|---|
| Bore | Conventional public raw TCP | Existing backend; repeated timeouts |
| Serveo | Native SSH jump/remote forwarding | Existing fallback; handshake failures |
| Iroh SSH | Substitute public TCP with identity-addressed QUIC / relay transport | First controlled experiment |
| Pigeons / dumbpipe | Same network model with generic byte-stream adapters | Candidate if upstream interface/maturity improves |
| Cloudflare Quick Tunnel | Existing HTTPS/WebSocket tunnel infrastructure | Experimental candidate only: current docs emphasize HTTP, older SSH examples are not current proof |
| Upterm | Replace whole SSH endpoint | Secondary candidate; actual Ansible semantics must be checked |
| Pinggy | Commercial SSH TCP relay | Free 60-minute limit conflicts with six hours |
| ngrok / Tailscale / NetBird | Mature managed service | Optional opt-in, not zero-registration default |
| Owner-provided relay | Invert constraint: user supplies infrastructure | Optional supported deployment model; not default |
| GitHub artifacts as data channel | Reuse existing control plane for arbitrary SSH traffic | Rejected: inefficient, unsuitable semantics and service usage |
| Workflow-native Ansible execution | Remove interactive SSH requirement | Useful independent fallback for automated testing only; not equivalent to RunRaft |

## Experiment design

The Iroh spike intentionally uses two jobs in the same workflow, exchanges only
a public SSH key and endpoint metadata via Actions artifacts, verifies the
release binary digest on both jobs, and exercises native SSH via ProxyCommand.
Both jobs have bounded eight-minute timeouts. This isolates transport from
nested dispatch. If it passes, integrate it into the existing lifecycle;
then rerun the normal nested-dispatch integration test.

Release: https://github.com/rustonbsd/iroh-ssh/releases/tag/0.2.12
Linux x86_64 asset digest from GitHub release metadata:
`6e39a6b22f14d683598600350ca642d3b67fd0b0a2f2a7b29928ad6cdf032826`.
Digest pins the bytes, not a security audit or independently signed provenance.

References:
- https://fnordig.de/2026/10/28/ssh-into-your-github-actions-runner-using-iroh/
- https://github.com/rustonbsd/iroh-ssh
- https://github.com/n0-computer/pigeons
- https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/
- https://github.com/valeriangalliat/action-sshd-cloudflared

## Follow-up decision: select Iroh as default

The isolated two-runner proof passed SSH authentication, sudo, native SCP/SFTP
round-trip, Ansible ping and cleanup: https://github.com/tbrandenburg/runraft/actions/runs/47908471777.
Iroh is promoted to the default for the Taskfile MVP, pending validation of the
full lifecycle. Keep Bore and Serveo explicitly opt-in: automatic fallback at
startup can hide failures and cannot guarantee a client-side route. An Iroh
transport identity is not authorization; continue to pin the separate SSH host
key and require the session's SSH public key.

Use the same pinned upstream 0.2.12 binary for both ends, with Linux x86-64,
Linux ARM64 and Apple Silicon macOS asset digests from GitHub release metadata.
Only Linux x86-64 has live test evidence. Do not fetch a mutable latest release.
Retain strict verification and fail closed on mismatches.

## MVP acceptance evidence

Full nested-dispatch integration passed on Linux x86-64:
https://github.com/tbrandenburg/runraft/actions/runs/47909258095.
All nine unit tests passed, as did the target smoke test. The controller used
the actual Taskfile, installed its checksum-verified transport, provisioned
a distinct GitHub runner, discovered its endpoint, verified SSH, exercised
sudo, Ansible ping/command and SCP/SFTP, and cancelled the target. GitHub
confirmed the target ended: https://github.com/tbrandenburg/runraft/actions/runs/47909421565.

The observed dispatch-to-ready time was approximately 20 seconds in this
single integration run; it is not a performance guarantee.

Remaining gates: fresh-fork usability, Linux ARM64/macOS ARM64 validation,
negative authentication/host-key tests, repeated sessions, sustained transfer
and latency/reconnection measurements, and duration testing up to the
permitted six-hour job maximum. Iroh's public relay/discovery services remain
external dependencies without an established RunRaft availability guarantee.
