# Security and privacy model

RunRaft creates a GitHub-hosted VM for testing the associated software project.
The public repository is a control plane, not a public shell.

## Default protections

- A new Ed25519 SSH key pair per session. Only the public key is dispatched.
- Dedicated loopback OpenSSH daemon, public-key authentication only, strict host
  key verification, no direct root login and no forwarding (including agent,
  X11, TCP, Unix socket and tunnels). Interactive TTY and SFTP remain enabled.
- The authorized key uses `restrict,pty` as defense in depth.
- Private local state is checked before normal commands: owner-only directory
  and file modes, no symlink or foreign owner. Ansible sockets use a separate
  owner-only directory with session-specific names.
- Raw SSH and Iroh logs are retained only on the VM. Public failure reporting
  uses generic stage messages. GitHub may still show workflow inputs and
  ordinary step output. Endpoint artifacts contain public metadata only.
- Automated tests use disposable targets and synthetic data; they test
  unauthorized keys, wrong host keys, denied forwarding, mode enforcement,
  and mutual rejection of keys from two simultaneously active sessions.

## What public means

GitHub Actions workflow logs, run metadata and public-key/endpoint metadata
can be visible to repository readers. Interactive SSH commands, remote files
and local Ansible output are not automatically sent to the public workflow
log. Traffic over OpenSSH is encrypted. Publishing data via a Git push,
artifact, CI log, application or other service may disclose it.

An Iroh endpoint is reachable by other peers, but OpenSSH requires the
session key. The pinned upstream iroh-ssh 0.2.12 server CLI does not expose
a peer allowlist; proxy mode does not expose a persistent client identity.
See [server and proxy implementation](https://github.com/rustonbsd/iroh-ssh/blob/0.2.12/src/api.rs)
and [CLI flags](https://github.com/rustonbsd/iroh-ssh/blob/0.2.12/src/cli.rs).
Do not claim Iroh-level peer filtering. Endpoint encryption is deferred:
the endpoint may also be discoverable through network metadata, and
encrypting it would not replace SSH authentication.

## Trust boundary

The GitHub provider, trusted repository administrators/workflow authors,
the authorized controller user and code executed on that VM are trusted.
The authorized runner user can use sudo; forwarding restrictions do not
sandbox that user or prevent them from creating their own network services.
A compromised controller, stolen session key, malicious workflow or
provider-level compromise is outside these protections. Other local processes
running as the same OS user can read that user's files. Public metadata
can expose timing and connection identifiers, and availability/denial of
service is not guaranteed. Avoid sensitive data and production credentials
on disposable CI infrastructure. Use a private repository if logs and
metadata must be restricted, subject to billing and quotas.

Never share .runraft/ or private keys. Named sessions have independent
keys, pins, and control sockets; the verified local transport is shared.
End a named session with task down NAME=name or explicitly stop all with
task down ALL=true;
start a new one if you suspect exposure. Report security issues without
posting keys or sensitive logs publicly.
