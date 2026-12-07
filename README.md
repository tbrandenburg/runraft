<div align="center">
  <img src="assets/logo.svg" alt="RunRaft sailboat logo" width="120" height="120">

  <h1>RunRaft</h1>

  <strong>Ephemeral compute on demand.</strong>

  <p>SSH-accessible development and testing infrastructure powered by CI runners.</p>
</div>

---

RunRaft provisions a GitHub Actions runner as a disposable remote environment for development and integration testing of the associated software project. Access it using standard OpenSSH and Ansible.

## Quick start

Requirements on a Linux x86-64/ARM64 or Apple Silicon macOS controller:

- [Go Task 3.44+](https://taskfile.dev/installation/)
- [GitHub CLI](https://cli.github.com/) (authenticated with permission to dispatch workflows)
- Git, Python 3.9+ and OpenSSH (`ssh`, `ssh-keygen`)
- Ansible, optional for configuration management

Log in to GitHub once, then fork and clone with one command (if you do not already have write access to the repository):

```sh
gh auth login
gh repo fork tbrandenburg/runraft --clone
cd runraft
task up
task ssh
```

If you already own a clone with write access, just enter its directory and run `task up`. Enable Actions on a new fork in GitHub if prompted. No additional accounts, repository secrets, registered SSH keys or tunnel configuration are required. RunRaft downloads and verifies Iroh automatically.

## Six commands

Run `task` to discover the complete everyday interface.

| Command | Description |
| --- | --- |
| `task up` | Start a runner or reconnect to the existing session |
| `task ssh` | Open an interactive shell |
| `task exec -- uname -a` | Execute a command remotely |
| `task inventory` | Print the generated Ansible inventory path |
| `task status` | Show session and live SSH status |
| `task down` | Stop the runner and clean up local state |

The default lifetime is 60 minutes. To request a longer **new** session:

```sh
task up TIMEOUT=360
```

The limit includes provisioning time. Only one active session per checkout is supported. Repeating `task up` reconnects to that session; it does not allocate another runner or change its original lifetime. If it has ended, run `task down` and then `task up`. Repeating `task down` is safe.

## Ansible and native SSH

Use your existing Ansible commands, with the generated inventory:

```sh
ansible -i "$(task inventory)" all -m ping
ansible-playbook -i "$(task inventory)" site.yml
task exec -- sudo -n id
task exec -- printf '%s\\n' 'hello world'
task down
```

For direct SSH and file transfer, use the generated configuration:

```sh
ssh -F .runraft/ssh_config runraft
scp -F .runraft/ssh_config ./file runraft:/tmp/
```

## How it works

1. The controller detects its GitHub repository from the Git origin and generates a temporary Ed25519 key pair.
2. It dispatches the workflow on the fork's default branch, sending only the public key and a random session identifier.
3. An Ubuntu 24.04 runner starts a key-only OpenSSH server on loopback and an [Iroh SSH](https://github.com/rustonbsd/iroh-ssh) endpoint. On the controller, native OpenSSH uses Iroh as its ProxyCommand. Both binaries are pinned by SHA-256.
4. A GitHub Actions artifact publishes only the endpoint, session/run identifiers and SSH host public key. The controller downloads it during the workflow.
5. The controller generates a local SSH configuration and Ansible inventory, pins the host key, then probes SSH before reporting readiness.
6. Cancellation or the job deadline destroys the VM and its SSH server. `task down` also removes the local session.

`.runraft/` is git-ignored and contains private local session state. Never share it. The private key is never passed to GitHub. The endpoint metadata can be discovered by others in public repositories; access is protected by key-only SSH and strict host-key verification, not by endpoint secrecy.

## Limitations and troubleshooting

- The [Iroh two-runner proof of concept](https://github.com/tbrandenburg/runraft/actions/runs/47908471777) passed native SSH, sudo, SCP/SFTP and Ansible ping. The [full Taskfile-driven cross-runner integration](https://github.com/tbrandenburg/runraft/actions/runs/47909258095) also passed, including provisioning, SSH, sudo, Ansible, file transfer and cancellation. Six-hour reliability is not yet demonstrated.
- Iroh is the default, with optional experimental transports selected explicitly using `task up TRANSPORT=bore` or `task up TRANSPORT=serveo`. Both previously failed in CI and are not recommended defaults. No automatic cross-transport failover is implemented. Iroh uses a session-scoped identity and can recover from a transport process crash up to three times without replacing the endpoint. Existing SSH streams can break; RunRaft does not replay user commands.
- Intel macOS and Windows controllers are not supported by this pinned binary set. Other transports may work on Linux/macOS but remain experimental.
- GitHub authentication and write access to the fork are required for cloud provisioning; a clone without GitHub access cannot dispatch a runner.
- RunRaft dispatches the workflow on the default branch. Commit changes to that branch before using them remotely.
- If provisioning fails or is interrupted, local state is retained. Use `task status`, repeat `task up` to reconnect, or use `task down`. If no run can be found, confirm in GitHub Actions that no matching workflow is active before removing `.runraft/` manually.
- Do not rerun an old remote workflow: start a new session with a fresh key instead.
- Pushes to the main branch changing the runner workflow/bootstrap trigger a bounded (five-minute maximum) SSH relay smoke test with its own ephemeral key. Unit and syntax checks run separately.
- [Cross-runner integration](https://github.com/tbrandenburg/runraft/actions/workflows/integration.yml) runs a separate controller job that dispatches the normal remote workflow with the automatically issued GitHub token, checks SSH, sudo, Ansible and SCP/SFTP, and cancels the target even on failure. The target is requested to stop after eight minutes, with a separate GitHub job maximum. Run the integration workflow manually from the Actions tab or trigger it by changing the workflow, scripts or Taskfile on main. No manually configured repository secrets are required.
- GitHub and the relay impose independent limits. Public runners may be free, while private repositories consume compute and artifact quotas. Do not use RunRaft for general-purpose VPS hosting, unrelated workloads or circumventing platform restrictions.

See [architecture decision 0001](docs/adr/0001-transport-selection.md), [RCA](docs/rca/2026-12-07-transport.md), [GitHub Actions usage limits](https://docs.github.com/en/actions/reference/limits) and [GitHub's additional product terms](https://docs.github.com/en/site-policy/github-terms/github-terms-for-additional-products-and-features).

## Reliability testing

The cross-runner test now exercises two complete sessions in succession, wrong SSH key and wrong host-key rejection, same-session reuse, endpoint pinning across reconnect, a 1 MiB round-trip transfer, and a deliberate Iroh process failure with recovery on the same VM. A retry applies to control-plane reads and side-effect-free readiness probes, never to arbitrary remote commands or ambiguous dispatch requests. The process restart budget is limited; failure to preserve the Iroh identity ends the target rather than silently changing trust. Long-duration reliability is still a separate test gate.

A separate [endurance workflow](.github/workflows/endurance.yml) runs a one-minute baseline on changes to the soak test, or can be manually dispatched for 1–345 minutes. It measures one continuous SSH stream and independent fresh connections, publishes timing/results as an artifact, and cancels its own target. Longer runs are opt-in and consume two GitHub runners. This leaves setup/cleanup headroom inside GitHub's six-hour job maximum; it does not claim six full hours of SSH uptime.

Reliability evidence: [ADR 0002](docs/adr/0002-session-reliability.md) records the verified crash-recovery and one-minute endurance baseline, the design constraints, and remaining test gates.

The older `task resume`, `task health`, `task ansible` and `task playbook` targets remain callable for compatibility, but are intentionally omitted from the everyday help. Maintainers can run `task test` or see all tasks with `task --list-all`.
