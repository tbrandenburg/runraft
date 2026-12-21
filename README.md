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
runraft run -- sh tests/check.sh
```

`runraft run` starts a disposable GitHub-hosted Ubuntu runner if needed, syncs your trusted local checkout to it (one way, local to remote), runs the command there and passes through its output and exit status. Later runs reuse the same runner. Only projects whose Git origin matches the RunRaft repository are eligible; arbitrary folders are not supported.

RunRaft turns a GitHub-hosted Ubuntu runner into a disposable SSH environment for development and integration testing of your project. Use the tools you already know: OpenSSH, SCP, Ansible and [Go Task](https://taskfile.dev/).

- **Fork and run.** Your existing GitHub account is enough; no third-party registration or manually configured repository secrets.
- **Real SSH.** Remote commands, file transfer and passwordless sudo on the target.
- **No tunnel setup.** Iroh is the only transport and is installed automatically, with a pinned SHA-256 checksum.
- **Disposable by design.** Up to five named runners per checkout, each with a bounded lifetime and explicit cleanup (five-runner validation is a release gate).

## Quick start

**Before you start.** You need a Linux x86-64 controller (the tested platform), a GitHub account with write access to the repository, and these tools: Git 2.37+, [GitHub CLI](https://cli.github.com/), [Go Task 3.44+](https://taskfile.dev/installation/), OpenSSH and rsync 3.2.3+ (also needed on the runner, which provides it). The checkout and its controller must have matching GitHub origins, and the controller checkout must stay in place because the installed CLI links to it. Go 1.25+ is optional: without it the installer downloads the prebuilt release binary. If GitHub prompts you to enable Actions on a new fork, enable it. GitHub usage policies, quotas and billing apply.

**1. One-time setup (interactive).** Skip fork and clone if you already have a writable clone of RunRaft.

```sh
gh auth login
gh repo fork tbrandenburg/runraft --clone
cd runraft
# Enable Actions on the fork if needed.
```

**2. Install the CLI (repeatable).**

```sh
task install
export PATH="$HOME/.local/bin:$PATH"  # also add to your shell profile
```

With Go 1.25+ on your PATH the installer builds from source. Without Go it downloads the latest release binary with `gh` and verifies its SHA-256 checksum. Set `RUNRAFT_INSTALL=release` to use the release binary even when Go is present. If your fork has no release, it falls back to the `tbrandenburg/runraft` release.

**3. Review, then trust.** Pause here. Review tracked files, untracked files and exclusions (`.runraftignore`): everything not ignored is uploaded to the runner. Then authorize this exact checkout root.

```sh
runraft trust
```

`runraft trust` records the exact checkout root (run it in any subdirectory) in your user-level Git configuration. It needs a GitHub origin matching the controller, never contacts GitHub, starts no worker and sends no files.

**4. Run the tests remotely, then stop the worker.**

```sh
runraft run -- sh tests/check.sh
runraft down
```

Success looks like the test summary from the runner, ending in `OK`, for example `Ran N tests` followed by `OK` (the count and time vary). The command exits with the remote status, so a failing test fails the command. Edit a file locally and rerun the same `runraft run` line: changes are synced to the reused runner. Run `runraft down` even when the command failed; it cancels the runner and removes local state. Otherwise the runner ends after the default 60-minute lifetime. While a worker starts, progress (worker name, new or reused, waiting for SSH, ready, files synced) appears on stderr. Revoke trust when finished or before replacing the checkout. This stops future syncs; it does not erase files already sent to a runner:

```sh
runraft untrust
```

Problems? See [troubleshooting](docs/guide.md#troubleshooting). CI checks that these quick-start commands stay in order, runs the test command against a synthetic worker on every pull request, and runs the whole journey against a real worker in the [integration workflow](https://github.com/tbrandenburg/runraft/actions/workflows/integration.yml). Interactive login, forking, enabling Actions and your file review stay manual; see [reliability](docs/reliability.md#onboarding-journey).

**5. Hand it to your agent.** Ask your agent to run `runraft skill` and follow the printed instructions when a remote Linux worker would help. The agent must read this output; it is the embedded [SKILL.md](skills/runraft/SKILL.md), written to stdout. It leaves agent configuration untouched and works offline without a worker.

```sh
runraft skill
```

## More about the CLI

The installer links `~/.local/bin/runraft` to a binary in this checkout.
Keep the checkout in place and rerun `task install` after updating it.
Use `task uninstall` from the same checkout to remove the CLI. This
leaves session state alone. Stop active runners separately.

The CLI passes arguments to the Go controller. Put options
before the command, for example `runraft --name web up`,
`runraft --name web ssh`, `runraft inventory` or `runraft --name web down`.
Use `runraft --help` for the controller options. Commands use this
checkout's GitHub origin and sessions from any directory. `exec` runs
remotely without uploading files; only `run` syncs.

### Run from a trusted checkout

`runraft run` starts or reuses a runner, syncs the local project one way
and executes the command in the matching subdirectory. Only `run` syncs files.
Use rsync 3.2.3+ on both ends. The checkout and controller must have
matching GitHub origins and the ready worker must belong to that repository.
Non-Git folders and unrelated repositories are ineligible.

After reviewing the checkout and its untracked files, authorize its exact
root from inside that project. Then run a command from any subdirectory.

```sh
runraft trust
runraft run -- pytest -q
runraft run --name worker -- sh -c 'make build && make test'

# Revoke trust when finished
runraft untrust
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

SSH, Ansible and the Task lifecycle commands below are the lower-level interface; the [quick start](#quick-start) is the main path.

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
