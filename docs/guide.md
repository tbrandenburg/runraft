# RunRaft user guide

[Back to RunRaft](../README.md)

## Requirements and setup

The controller needs Go Task 3.44+, GitHub CLI, Git 2.37+, Python 3.9+, and OpenSSH
(`ssh`, `ssh-keygen`). Ansible is optional. Iroh is downloaded automatically
and verified against a pinned release digest. Linux x86-64 is live-tested;
Linux ARM64 and Apple Silicon macOS have pinned assets but are not yet
live-tested. Intel macOS and Windows are not supported by the default transport.

Use a GitHub account with permission to dispatch workflows. For a new checkout:

```sh
gh auth login
gh repo fork tbrandenburg/runraft --clone
cd runraft
task up
```

If you own the repository, clone it directly instead. The Git origin must
point to your writable GitHub repository. Enable Actions on a fork in the
GitHub UI if required. There is no separate relay registration, repository
secret or registered SSH key to configure.

RunRaft dispatches the workflow code on the repository's default branch, so
changes to the workflow, scripts or controller must be on that branch to take
effect remotely. Local edits to your project do not need to be pushed:
`runraft trust` and `runraft untrust` manage the user-level
`runraft.trustedRoot` Git setting for the current checkout. They need no
worker, GitHub access or Python. `runraft run` never grants trust itself. It
syncs the trusted checkout (one way, local to remote) before
running your command. `task exec` and `runraft exec` do not sync files.

## Lifecycle

| Command | Behavior |
| --- | --- |
| `task up` | Start a new runner or rediscover and probe the existing session |
| `task ssh` | Interactive OpenSSH shell |
| `task exec -- uname -a` | Execute a remote command |
| `task inventory` | Print the inventory path on stdout |
| `task status` | Read workflow status and probe SSH if ready |
| `task down` | Request cancellation, confirm termination and remove local state |

The default lifetime is 60 minutes; set `TIMEOUT` to 5–360 minutes for a new
session. The time limit includes provisioning. A repeated up for the same
name does not extend the lifetime or allocate a new VM. For an ended session,
use down and then up. Repeating down when no session exists is safe.

### Named instances and groups

- `task up NAME=db` creates or reconnects to db. No name means runraft.
- `task up COUNT=5` selects node-1 through node-5.
- `task up NAME=worker COUNT=3` selects worker-1 through worker-3.
- `task ssh NAME=db`, `task exec NAME=db -- hostname`, and
  `task down NAME=db` target only db.
- `task status` checks all tracked sessions; NAME selects one.
- `task inventory` generates a combined inventory from locally last-ready
  sessions; NAME selects one. Check live status before using an older
  inventory, and regenerate after lifecycle changes.
- `task down ALL=true` explicitly cancels every tracked instance in this
  checkout. Plain down targets only runraft. NAME and ALL cannot be combined.

The initial cap is five tracked instances per checkout, including ended
or partially provisioned sessions; this is a local guardrail, not an
account quota or an availability guarantee. Provisioning is parallel and
each VM has its own lifetime, public/private key, host pin and run ID.
A smaller COUNT does not scale down: only explicit down removes instances.
If a batch partially fails, the command returns nonzero and keeps both
successful and unresolved session state. Inspect status and retry the
same names or cancel them explicitly. A checkout-level lock serializes
lifecycle and inventory changes. Interactive shells do not hold the lock.

State lives under `.runraft/instances/<name>/`; the verified Iroh binary
and combined inventory are shared locally. The empty private project
directory and verified binary may remain after the final down; no active
session credentials remain if cancellation is confirmed.

**Upgrade:** stop all active sessions before updating from the earlier
single-session layout. Old local session files are rejected, not silently
migrated or erased. If already upgraded with a live old session, return
to the previous checked-out revision, run task down, then upgrade.

```sh
task up TIMEOUT=120
task exec -- sudo -n id
task exec -- printf '%s\n' 'hello world'
task status
task down
```

To use Ansible, install it on the controller, then run
`ansible -i "$(task inventory)" all -m ping` or
`ansible-playbook -i "$(task inventory)" site.yml`. Direct SSH and SCP use
`-F .runraft/instances/runraft/ssh_config` and the alias `runraft`.

## Security and transport

The controller generates an ephemeral Ed25519 key pair and dispatches the
target with only its public key and a random session identifier. The runner
starts an isolated key-only OpenSSH server on loopback. GitHub Actions
publishes small endpoint metadata and the SSH host public key as an artifact.
The controller pins the host key before probing SSH and creating a ready
inventory. Iroh is checksum-verified on both ends.

The git-ignored `.runraft/` contains the private controller key and session
state. Never share it. Public repositories may expose endpoint metadata;
authorization comes from SSH public-key authentication and strict host-key
verification, not secrecy of the endpoint. SSH forwarding is disabled by
server policy and the authorized-key restrictions; interactive TTY, SFTP and
Ansible remain supported. Public failure logs contain only stage-level
messages, not raw SSH or Iroh diagnostics. See [security model](security.md). The runner user has passwordless
sudo. Use trusted code and avoid placing sensitive data or production
credentials on the disposable VM.

Iroh is the default. Its identity remains scoped to the VM and the supervisor
can restart its process up to three times without changing the published
identity. A crash may interrupt active SSH streams; commands are never replayed
automatically. If OpenSSH dies, identity cannot be preserved, or the recovery
budget is exhausted, the session ends.

Iroh is the only supported transport. Other transports were
investigated but removed from the runtime; see the historical RCA.

Ansible reuses a short-lived, session-specific OpenSSH control connection.
Direct SSH commands and security checks still open independent connections.
The inventory sets a 45-second SSH connection timeout. No arbitrary user
command is automatically replayed.

## Troubleshooting

| Symptom | Action |
| --- | --- |
| Missing prerequisite or login | Install the tool named in the error or run `gh auth login` (`GH_TOKEN`/`GITHUB_TOKEN` also work). |
| `untrusted workspace` | Review the project, then run `runraft trust` inside it. Revoke with `runraft untrust`; this does not erase files already sent. |
| `runraft: command not found` after install | Add `~/.local/bin` to `PATH`: `export PATH="$HOME/.local/bin:$PATH"`. |
| No write access | Fork and clone the fork rather than the upstream project. |
| Workflow disabled | Enable Actions on your fork and retry. |
| Startup interrupted or SSH unavailable | Run `task status`, then repeat `task up` to rediscover the same session. |
| Workflow ended | Run `task down`, then `task up`. |
| Cancellation not confirmed | Retry `task down`; local state is retained until termination is observed. |
| No matching run visible | Check the repository's Actions page before removing `.runraft/` manually. A dispatch response may have been lost. |
| Host-key mismatch | Do not disable SSH verification. Stop the session and investigate. |

Do not rerun an old remote workflow: start a new session with a fresh key.
Maintainer tasks are available through `task --list-all`.

## Cost and permitted use

GitHub and the external relay impose independent limits. Standard public
runners may be free, while private repositories consume compute and artifact
quotas. GitHub's maximum job duration is six hours, including setup.
The external relay is best effort and no six-hour connectivity guarantee
has been established.

Use RunRaft only for development and integration testing of the associated
software project, not unrelated general-purpose hosting or circumventing
platform restrictions. See [GitHub Actions limits](https://docs.github.com/en/actions/reference/limits)
and [GitHub additional product terms](https://docs.github.com/en/site-policy/github-terms/github-terms-for-additional-products-and-features).
