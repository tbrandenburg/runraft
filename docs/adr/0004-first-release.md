# ADR 0004 — v0.1.0 scope and release gates

Status: accepted, release candidate tests pending.

One transport (Iroh), one Ubuntu target, six everyday tasks. Remove Bore
and Serveo runtime branches and unreleased compatibility wrappers.
Retain existing security, session identity and bounded crash recovery.
Linux x86-64 is the supported controller; other pinned platforms are experimental.

The second lifecycle in run 47912153660 failed with a banner-exchange
timeout during an Ansible command after successful provisioning and ping.
The earlier lifecycle passed all checks. This is a genuine intermittent
connection failure, not a confirmed root cause. Use native Ansible SSH
multiplexing with a session-specific socket, 60s idle persistence and 45s
connection timeout. Direct SSH remains independent so negative authentication
tests cannot reuse an authenticated master. Do not retry arbitrary commands.

Three complete lifecycles in one integration workflow are the minimum
repeatability gate. Run a 15-minute endurance test. Test a fresh fork
before calling the onboarding experience verified. Long-duration operation
and more platforms are explicitly outside first-release support.

Release via task release bump=minor (initial v0.1.0), patch or major.
Require a clean checkout of the remote default branch and successful
unit/integration/endurance workflows for the exact commit. No separate
version file, release framework, package distribution or signing automation.
