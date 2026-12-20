<div align="center">
  <img src="assets/logo.svg" alt="RunRaft sailboat logo" width="112" height="112">

  <h1>RunRaft</h1>

  <p><strong>Ephemeral compute on demand.</strong></p>
  <p>SSH into a GitHub Actions runner. Test your code. Tear it down.</p>

  <p>
    <a href="https://github.com/tbrandenburg/runraft/actions/workflows/test.yml"><img src="https://github.com/tbrandenburg/runraft/actions/workflows/test.yml/badge.svg?branch=main" alt="Unit tests"></a>
    <a href="https://github.com/tbrandenburg/runraft/actions/workflows/integration.yml"><img src="https://github.com/tbrandenburg/runraft/actions/workflows/integration.yml/badge.svg?branch=main" alt="Cross-runner integration"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT license"></a>
  </p>

  <p><a href="#quick-start">Quick start</a> · <a href="#commands">Commands</a> · <a href="#ansible">Ansible</a> · <a href="docs/guide.md">User guide</a></p>
</div>

```sh
task up
task ssh
# Work on the runner; exit the remote shell when done.
task down
```

RunRaft turns a GitHub-hosted Ubuntu runner into a disposable SSH environment for development and integration testing of your project. Use the tools you already know: OpenSSH, SCP, Ansible and [Go Task](https://taskfile.dev/).

- **Fork and run.** Your existing GitHub account is enough; no third-party registration or manually configured repository secrets.
- **Real SSH.** Remote commands, file transfer and passwordless sudo on the target.
- **No tunnel setup.** Iroh is the only transport and is installed automatically, with a pinned SHA-256 checksum.
- **Disposable by design.** Up to five named runners per checkout, each with a bounded lifetime and explicit cleanup (five-runner validation is a release gate).

## Quick start

Install [Go Task 3.44+](https://taskfile.dev/installation/), [GitHub CLI](https://cli.github.com/), Git, Python 3.9+ and OpenSSH. A GitHub account with write access to the repository is required.

**1. Fork and clone**

```sh
gh auth login
gh repo fork tbrandenburg/runraft --clone
cd runraft
```

Already have a writable clone? Skip the fork step. If GitHub prompts you to enable Actions on a new fork, enable it before starting.

**2. Start a runner**

```sh
task up
task exec -- uname -a
task ssh
```

**3. Stop it**

Exit the remote shell, then run:

```sh
task down
```

The default session is 60 minutes. For a new session with a longer lifetime, use `task up TIMEOUT=360`. GitHub's six-hour job limit includes setup; six hours of uninterrupted SSH are not guaranteed.

## Optional global CLI

From the checkout, with Go 1.25+ installed, run:

```sh
task install
export PATH="$HOME/.local/bin:$PATH"  # also add to your shell profile
cd /tmp
runraft status
runraft up
runraft exec -- uname -a
runraft down
```

The installer links `~/.local/bin/runraft` to a binary in this checkout.
Keep the checkout in place and rerun `task install` after updating it.
Use `task uninstall` from the same checkout to remove the CLI. This
leaves session state alone. Stop active runners separately.

The CLI passes arguments to the existing Python controller. All quick-start
prerequisites still apply. Put options before the command, for example
`runraft --name web up`, `runraft --name web ssh`,
`runraft inventory` or `runraft --name web down`.
Use `runraft --help` for the controller options.
Commands use this checkout's GitHub origin and sessions from any directory.
`exec` runs remotely without uploading files from the current directory.

### Agent skill

`runraft skill` prints the complete embedded SKILL.md to stdout. It works
without Python, a worker or network access. An agent can read it directly
or you can install a copy once for future sessions.

```sh
runraft skill                   # inspect or pipe to another tool
runraft skill install           # shared location for Codex and OpenCode
runraft skill install claude    # Claude Code
runraft skill uninstall         # remove the shared copy
```

Choose one location per agent. OpenCode also reads the shared and Claude
locations, so a separate OpenCode copy is usually unnecessary.

| Target | User skill file under the home directory |
| --- | --- |
| [Codex](https://learn.chatgpt.com/docs/build-skills) (default) | `.agents/skills/runraft/SKILL.md` |
| [Claude Code](https://code.claude.com/docs/en/skills) (`claude`) | `.claude/skills/runraft/SKILL.md` |
| [OpenCode](https://opencode.ai/docs/skills/) (`opencode`) | `.config/opencode/skills/runraft/SKILL.md` |

Start a fresh local agent session with `runraft` on PATH. Installation only
adds instructions. It grants no workspace trust. Use the same target with
`uninstall` to remove an unchanged copy. Different files, including older
versions, are preserved. Compare them with `runraft skill` before updating.
CI checks installation in a temporary home and runs the example against a
fake worker. Whether an agent chooses the skill depends on the session.

### Run from a trusted checkout

`runraft run` starts or reuses a runner, syncs the local project one way
and executes the command in the matching subdirectory. Only `run` syncs files.
Use rsync 3.2.3+ on both ends. The checkout and controller must have
matching GitHub origins and the ready worker must belong to that repository.
Non-Git folders and unrelated repositories are ineligible.

After reviewing the checkout and its untracked files, authorize its exact
root from inside that project. Then run a command from any subdirectory.

```sh
git config --global --add runraft.trustedRoot "$(git rev-parse --show-toplevel)"
runraft run -- pytest -q
runraft run --name worker -- sh -c 'make build && make test'

# Revoke trust when finished
git config --global --fixed-value --unset-all runraft.trustedRoot "$(git rev-parse --show-toplevel)"
```

Progress goes to stderr. Remote output and exit status pass through.
Runs sharing a worker and workspace queue locally. Edit files locally and
rerun to sync changes. A normally finished or timed-out session can be
replaced automatically. An ambiguous failure stops the command without
retrying user work. Interrupting SSH leaves the worker available and does
not guarantee the remote process stopped. Use `runraft down` when done.

Trust is path-based. Revoke it before replacing a checkout. Sync sends
regular tracked files with local edits and untracked files permitted by
Git's standard ignores. A root `.runraftignore` uses Git exclude patterns
and also applies to tracked files. Symlinks, Git and controller state,
.env files and common key names are skipped. Filename filters cannot
detect every secret. Explicitly exclude sensitive paths before trusting.
Deletions apply to previously synced files. Worker-created caches remain.
Excluding a previously uploaded file does not erase the old copy. Tear
down the worker if sensitive content was sent.

## Commands

| Command | What it does |
| --- | --- |
| `task up` | Start a runner or reconnect to the existing session |
| `task ssh` | Open an interactive SSH shell |
| `task exec -- uname -a` | Run a command remotely |
| `task inventory` | Print the generated Ansible inventory path |
| `task status` | Show workflow status and check SSH |
| `task down` | Stop the runner and remove local state |

Run `task` to see these six commands. Repeat `task up` to reconnect without allocating another VM; repeat `task down` safely. For an expired session, run `task down` before starting a new one.

## Multiple instances

```sh
task up NAME=web
task up NAME=db
task ssh NAME=db
task down NAME=db

task up NAME=worker COUNT=3
task status
ansible -i "$(task inventory)" all -m ping
task down ALL=true
```

`COUNT=5` without a name creates `node-1` through `node-5`.
Without a selector, shell, exec and down target the default `runraft`
instance; status and inventory cover all tracked/last-ready instances.
Batch up reuses matching names; it does not delete extra instances.
See the [user guide](docs/guide.md) for limits and partial-failure behavior.

## Ansible

No custom Ansible plugin is required. Install [Ansible](https://docs.ansible.com/ansible/latest/installation_guide/intro_installation.html) on your controller and use the generated inventory with your existing playbooks.

```sh
task up
ansible -i "$(task inventory)" all -m ping
ansible-playbook -i "$(task inventory)" site.yml
task down
```

You can also use native tools directly with the generated SSH configuration:

```sh
ssh -F .runraft/instances/runraft/ssh_config runraft
scp -F .runraft/instances/runraft/ssh_config ./file runraft:/tmp/
```

## Parallel coding agents

See the optional [Credenvoy + OpenCode + Dagu example](examples/agents/) for credential bootstrap over SSH, two parallel development workers, and local patch collection. Synthetic CI does not use real provider credentials; live inference is explicitly opt-in.

## How it works

```mermaid
flowchart LR
    C["Your controller<br/>Task · SSH · Ansible"]
    G["GitHub Actions<br/>dispatch · endpoint artifact"]
    R["Ephemeral Ubuntu runner<br/>OpenSSH · sudo"]
    C -->|"GitHub API"| G
    G -->|"start"| R
    C <-->|"SSH over Iroh"| R
```

RunRaft generates a session-specific SSH key, dispatches the workflow and retrieves the endpoint and public host key through a GitHub Actions artifact. OpenSSH verifies the target host key and uses Iroh as its transport. Private controller keys stay local in the git-ignored `.runraft/` directory. Only the session's SSH key is authorized; shell commands and files are not automatically published. SSH forwarding is disabled. Public repositories expose workflow metadata and logs, not private VM access. See the [security model](docs/security.md).

## Status and limits

RunRaft is an early MVP, tested on Linux x86-64. Pinned transport binaries are also available for Linux ARM64 and Apple Silicon macOS; those controllers are not yet live-tested. Windows and Intel macOS are not supported by the default transport.

[Cross-runner tests](https://github.com/tbrandenburg/runraft/actions/runs/47910465745) have demonstrated provisioning, SSH, sudo, Ansible, file transfer, rejection of incorrect keys, same-VM recovery after an Iroh process crash and cleanup. A [one-minute endurance run](https://github.com/tbrandenburg/runraft/actions/runs/47910684372) passed. The six-command interface has its own live [regression workflow](https://github.com/tbrandenburg/runraft/actions/workflows/integration.yml).

> [!IMPORTANT]
> RunRaft is for development and testing of the associated software project, not general-purpose VPS hosting. GitHub usage policies, quotas and billing apply, and external relay availability is best effort. Six-hour endurance has not yet been established. Do not store sensitive data on a disposable runner.

## Learn more

| Resource | Purpose |
| --- | --- |
| [User guide](docs/guide.md) | Setup, lifecycle, troubleshooting and advanced options |
| [Reliability and development](docs/reliability.md) | Test evidence, endurance testing and contribution workflow |
| [Architecture decisions](docs/adr/) | Why the system works the way it does |
| [Root cause analysis](docs/rca/2026-12-07-transport.md) | Transport investigation and measured failures |
| [Issues](https://github.com/tbrandenburg/runraft/issues) | Report bugs or suggest improvements |

## License

[MIT](LICENSE). Built on [Go Task](https://taskfile.dev/), [GitHub CLI](https://cli.github.com/), [OpenSSH](https://www.openssh.com/) and [Iroh SSH](https://github.com/rustonbsd/iroh-ssh).
