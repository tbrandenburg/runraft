<div align="center">
  <img src="assets/logo.svg" alt="RunRaft sailboat logo" width="120" height="120">

  <h1>RunRaft</h1>

  <strong>Ephemeral compute on demand.</strong>

  <p>SSH-accessible development and testing infrastructure powered by CI runners.</p>
</div>

---

RunRaft provisions a GitHub Actions runner as a disposable remote environment for development and integration testing of the associated software project. Access it using standard OpenSSH and Ansible.

## Quick start

Requirements on a Linux or macOS controller:

- [Go Task](https://taskfile.dev/installation/)
- [GitHub CLI](https://cli.github.com/) (authenticated with permission to dispatch workflows)
- Git, Python 3.9+ and OpenSSH (`ssh`, `ssh-keygen`)
- Ansible, optional for configuration management

Fork this repository on GitHub (unless you already have write access), then clone **your fork**. Enable Actions on the fork in the GitHub UI if GitHub requires it. No third-party accounts, manually configured repository secrets, registered SSH keys or purchased domains are needed.

```sh
gh auth login
git clone https://github.com/YOUR-USERNAME/runraft.git
cd runraft
task up
task ssh
```

The default session lifetime is 60 minutes. For a longer integration test:

```sh
task up TIMEOUT=360
```

The limit includes provisioning time. Only one active session per local checkout is supported. Use `task down` when done.

## Commands

| Command | Description |
| --- | --- |
| `task` | List tasks |
| `task up` | Provision and verify SSH access |
| `task status` | Show workflow status and URL |
| `task ssh` | Open an interactive shell |
| `task exec -- uname -a` | Run a command remotely |
| `task inventory` | Print the generated inventory path |
| `task ansible -- -m ping` | Run an Ansible ad-hoc command |
| `task playbook -- site.yml` | Apply an Ansible playbook |
| `task down` | Cancel the workflow and remove local state |
| `task test` | Run local unit and shell syntax tests |

Example:

```sh
task up
task exec -- sudo -n id
task ansible -- -m ping
task ansible -- -m command -a 'uname -a'
ansible-playbook -i "$(task inventory)" site.yml
task down
```

## How it works

1. The controller detects its GitHub repository from the Git origin and generates a temporary Ed25519 key pair.
2. It dispatches the workflow on the fork's default branch, sending only the public key and a random session identifier.
3. An Ubuntu 24.04 runner starts a key-only OpenSSH server on loopback and establishes a TCP tunnel through the public [Bore](https://github.com/ekzhang/bore) relay, or falls back to [Serveo](https://serveo.net/docs/) private SSH forwarding on port 443.
4. A GitHub Actions artifact publishes only the endpoint, session/run identifiers and SSH host public key. The controller downloads it during the workflow.
5. The controller generates a local SSH configuration and Ansible inventory, pins the host key, then probes SSH before reporting readiness.
6. Cancellation or the job deadline destroys the VM and its SSH server. `task down` also removes the local session.

`.runraft/` is git-ignored and contains private local session state. Never share it. The private key is never passed to GitHub. The public TCP endpoint can be discovered by others; access is protected by key-only SSH and strict host-key verification, not by endpoint secrecy.

## Limitations and troubleshooting

- Early MVP: Linux/macOS controller, one Ubuntu x86-64 runner, two best-effort anonymous relays. End-to-end compatibility and six-hour reliability still need verification.
- Both anonymous relays are best effort. Startup falls back from Bore to Serveo, but a tunnel failure during an established session ends the job. Automatic reconnection is not implemented. Serveo's relay host key is pinned to its documented Ed25519 fingerprint.
- GitHub authentication and write access to the fork are required for cloud provisioning; a clone without GitHub access cannot dispatch a runner.
- RunRaft dispatches the workflow on the default branch. Commit changes to that branch before using them remotely.
- If provisioning fails or is interrupted, local state is retained. Use `task status` and `task down`. If no run can be found, confirm in GitHub Actions that no matching workflow is active before removing `.runraft/` manually.
- Do not rerun an old remote workflow: start a new session with a fresh key instead.
- Pushes to the main branch changing the runner workflow/bootstrap trigger a bounded (five-minute maximum) SSH relay smoke test with its own ephemeral key. Unit and syntax checks run separately.
- [Cross-runner integration](https://github.com/tbrandenburg/runraft/actions/workflows/integration.yml) runs a separate controller job that dispatches the normal remote workflow with the automatically issued GitHub token, checks SSH, sudo, Ansible and SCP/SFTP, and cancels the target even on failure. The target has an eight-minute hard timeout. Run the integration workflow manually from the Actions tab or trigger it by changing the workflow, scripts or Taskfile on main. No manually configured repository secrets are required.
- GitHub and the relay impose independent limits. Public runners may be free, while private repositories consume compute and artifact quotas. Do not use RunRaft for general-purpose VPS hosting, unrelated workloads or circumventing platform restrictions.

See [GitHub Actions usage limits](https://docs.github.com/en/actions/reference/limits) and [GitHub's additional product terms](https://docs.github.com/en/site-policy/github-terms/github-terms-for-additional-products-and-features).
