# Parallel coding agents with RunRaft, Credenvoy and Dagu

This optional example uses two of RunRaft's five supported instances for
independent development tasks on the committed RunRaft source. Dagu runs
on the controller; OpenCode and Credenvoy run on fresh Linux x86_64 workers.
No extra relay, private networking, remote Dagu service or GitHub write
credential on the workers is required.

Pinned assets: Credenvoy v0.2.0 standalone Python, OpenCode v2.4.6
baseline Linux binary, Dagu v2.28.1 Linux binary. Each download is checked
against the release asset's SHA-256 digest before execution. If Dagu is
already on the local PATH, the example uses that installation; use the
pinned release for reproducibility. Python 3.11+ is needed on workers
(Ubuntu 24.04). The automatic controller Dagu installer supports Linux
x86_64; other supported controllers can install Dagu separately.

## Offline-authentication integration test (no provider calls)

From a clean writable RunRaft checkout with authenticated gh and Task:

```sh
bash examples/agents/run.sh --synthetic
```

This still needs Internet access for the CI infrastructure and release
downloads, but does not contact a model provider. It uses a random fake
token, verifies the exact credential and native V2 credential store and database mode without logging
the value, executes two overlapping Dagu steps and collects two
deterministic Git patches. The patches are applied to a throwaway clone
to verify reconciliation. This tests the real released Credenvoy and
OpenCode binaries, not live inference. The test stops only its two named
instances on exit.

## Opt-in live inference (local controller only)

OpenAI API-key authentication is the default. Supply your own authorized
`OPENAI_API_KEY` through your local secret manager and set
`RUNRAFT_AGENT_MODEL` to an available full identifier `openai/<model-id>`.
Then:

```sh
bash examples/agents/run.sh --live
```

For Copilot, supply `GITHUB_COPILOT_OAUTH_TOKEN` and an available
`github-copilot/<model-id>` identifier instead:

```sh
RUNRAFT_AGENT_PROVIDER=github-copilot bash examples/agents/run.sh --live
```

Both providers use the same Credenvoy V2 native import route. OpenAI
uses API billing and project/account rate limits; choose a restricted,
revocable key with an appropriate usage budget. Copilot uses the
upstream OAuth credential, not an arbitrary GitHub PAT or inference token.
CI tests both with synthetic credentials and never calls either provider.

The example refuses to reuse agent-1/agent-2. Do not run competing
lifecycle commands against these names while it is active. Each VM
has a 45-minute lifetime, and the graph caps each agent step at 30 minutes.
The local controller must have room for two additional instances.

The token travels as a single line through encrypted SSH stdin and is
temporarily exported only during Credenvoy's native installation.
No workflow inputs, repository secrets, artifacts, Dagu environment or
CLI arguments contain the token. The agent's native credential store remains
on the VM. **Credenvoy is not a vault**; the agent and anyone with
sufficient VM access could read it. Use only a trusted controller, code,
agent and infrastructure, and a credential you are authorized to use
this way. Do not place production credentials or sensitive code on public
CI infrastructure. Prompts are not a security sandbox. Revoking the
original credential remains your responsibility. Reuse across VMs does
not increase Copilot entitlements and may encounter rate limits or
refresh issues. No live OpenAI or Copilot inference, entitlement or refresh behavior is
verified by synthetic CI.

Both workers receive the same committed Git bundle without controller
GitHub tokens, then work in separate directories. Dagu invokes the two
prompts in parallel and joins after both succeed. It collects binary
patches (including new files), not pushes or PRs. Live results are
untrusted and not automatically merged or executed. Inspect them for
secret leakage, unwanted changes and conflicts before applying them.
Private git-ignored `.agent-results.*` directories contain results and
Dagu state; remove them when finished. Agent logs remain remote and
are not uploaded. Cleanup attempts termination even on failure; if
cancellation cannot be confirmed, inspect `task status`.

All usage must remain associated with the software project and comply
with GitHub Actions and Copilot usage policies. No token is needed in CI.

### Dagu execution environment

The checked-in DAG is a template. The launcher renders a private per-run
DAG with an absolute working directory and an explicit allowlist of
nonsecret settings (HOME, PATH, result directory, mode, commit and model).
Automatic dotenv loading is disabled. Dagu starts with only HOME, PATH
and its private DAGU_HOME in its process environment. The preflight step
checks actual step visibility, tools and absence of OpenAI/GitHub/Copilot tokens
before parallel work. The rendered DAG stays in the private results directory.

The first synthetic run ([48155499096](https://github.com/tbrandenburg/runraft/actions/runs/48155499096)) verified credential delivery and private native auth on both VMs, but Dagu did not inherit RUNRAFT_AGENT_OUTPUT. This correction avoids implicit inheritance; the full regression must pass before claiming end-to-end compatibility.

The earlier successful V1 synthetic run ([48156861806](https://github.com/tbrandenburg/runraft/actions/runs/48156861806)) validated Dagu parallel execution and reconciliation. The V2 upgrade requires new synthetic runs for both providers; historical V1 success is not a V2 compatibility claim.

## Manually triggered live OpenAI smoke test

Set the repository Actions secret `OPENAI_API_KEY` using GitHub settings
or `gh secret set OPENAI_API_KEY`. Never enter the key as a dispatch input.
Run the **OpenCode V2 live OpenAI smoke** workflow on main via the Actions
UI, or from the checkout:

```sh
gh workflow run openai-smoke.yml --ref main -f model=openai/gpt-5-mini
```

Select a model available to your API project. This is intentionally a
small, billable inference test, not the autonomous coding workflow.
One disposable VM (10-minute lifetime) installs the pinned binaries and
uses Credenvoy to import the actual secret. OpenCode receives a fixed
nonce response challenge in an empty workspace, with no auto-permission
flags. The request process is limited to 120 seconds plus termination
grace. A successful response must match the nonce with no tool events.
No raw model transcript or credential export is published. Cancellation
is checked on exit and by a final workflow step. Routine push/PR CI
remains synthetic and does not receive this secret. A single smoke
request does not validate multi-agent live coding or impose a hard API
spend ceiling; use a restricted, revocable project key and usage controls.
