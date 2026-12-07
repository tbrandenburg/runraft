<div align="center">
  <img src="assets/logo.svg" alt="RunRaft sailboat logo" width="120" height="120">

  <h1>RunRaft</h1>

  <strong>Ephemeral compute on demand.</strong>

  <p>SSH-accessible development and testing infrastructure powered by CI runners.</p>
</div>

---

RunRaft aims to turn GitHub Actions runners into disposable remote development and integration-testing environments accessible through standard SSH and Ansible.

## Design goals

- **Fork and run:** no repository secrets, third-party accounts, purchased domains or dedicated relay servers required for the default transport.
- **Native SSH:** standard OpenSSH connectivity, remote commands, SCP, SFTP and Ansible.
- **Ephemeral by design:** provision a runner when needed and destroy it after testing.
- **Simple lifecycle:** manage remote environments from a small local CLI.
- **Portable transports:** replaceable tunnel backends, without coupling the project to one relay provider.
- **Secure defaults:** per-session SSH keys, verified host keys, least-privilege workflow permissions and explicit workflow dispatch.

## Proposed CLI

The following interface is a design sketch, not an implemented command set.

```sh
runraft up
runraft ssh
runraft exec uname -a
runraft inventory
runraft status
runraft down
```

Ansible integration is intended to be straightforward:

```sh
ansible-playbook -i "$(runraft inventory)" site.yml
```

## How it will work

1. Dispatch a workflow in a repository you control using your existing GitHub authentication.
2. Start a disposable GitHub-hosted runner and configure key-only OpenSSH.
3. Establish an outbound tunnel through a supported relay and discover the SSH endpoint.
4. Generate a local SSH configuration and Ansible inventory, with host-key verification.
5. Connect, develop and test; cancel the workflow when finished.

A registration-free transport is the preferred default. Serveo, Bore and other alternatives are candidates to evaluate, not confirmed production dependencies.

## Status

Early concept / pre-alpha. The CLI, workflow and transport integration have not been implemented or tested yet.

GitHub-hosted jobs are subject to execution limits (normally up to six hours per job), availability, billing and applicable usage policies. Anonymous relays may impose independent limits or disconnect. RunRaft is intended for development and testing of the associated software project, not general-purpose VPS hosting or circumventing platform restrictions.

See [GitHub Actions usage limits](https://docs.github.com/en/actions/reference/limits) and [GitHub's additional product terms](https://docs.github.com/en/site-policy/github-terms/github-terms-for-additional-products-and-features).
