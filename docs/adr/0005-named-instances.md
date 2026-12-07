# ADR 0005 — Named instances and bounded parallel provisioning

Accepted for implementation; five-instance live validation required.

Use Vagrant-like named instances, Compose-like count expansion, and native
Ansible inventory while keeping six Task targets. Default instance and
inventory hostname remain runraft. Explicit ALL=true is mandatory for
bulk cancellation. COUNT selects or creates names; it is not desired-state
reconciliation and never deletes extras.

One project lock protects lifecycle/inventory mutations. The existing
single-session helper runs as a separate process per named instance,
preserving independent state, credentials and error handling. Up to five
workers start concurrently. Partial failures retain state and return
nonzero. No shared VM keys, command queue, scheduler, remote daemon or
additional service. A checksum-verified local transport binary is shared.

The cap is per checkout, not a way to evade GitHub account-level quotas.
Only use for development and integration testing of the associated project.
No claim of five-instance reliability until live CI demonstrates it.

Old single-session state is refused rather than silently moved; stop old
sessions before upgrading. Keep the empty private project directory and
cached transport so lifecycle locking remains stable.
