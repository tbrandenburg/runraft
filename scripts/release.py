#!/usr/bin/env python3
"""Publish a tested commit using Git tags and GitHub Releases (no version file)."""
import argparse
import json
import re
import subprocess
import sys

import runraft

VERSION = re.compile(r"v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)")
GATES = ("test.yml", "integration.yml", "endurance.yml")


def version_tuple(tag):
    match = VERSION.fullmatch(tag)
    return tuple(map(int, match.groups())) if match else None


def next_version(tags, bump):
    if bump not in ("major", "minor", "patch"):
        raise ValueError("bump must be major, minor or patch")
    versions = [version_tuple(tag) for tag in tags if version_tuple(tag) is not None]
    major, minor, patch = max(versions, default=(0, 0, 0))
    if bump == "major":
        major, minor, patch = major + 1, 0, 0
    elif bump == "minor":
        minor, patch = minor + 1, 0
    else:
        patch += 1
    return f"v{major}.{minor}.{patch}"


def remote_tags(repo):
    # Read tags through authenticated GitHub API; include unpublished tags.
    rows = runraft.gh_read("api", "--paginate", "repos/" + repo + "/tags",
                           "--jq", ".[].name")
    return rows.splitlines()


def check_gates(repo, branch, sha):
    for workflow in GATES:
        rows = json.loads(runraft.gh_read(
            "run", "list", "-R", repo, "--workflow", workflow,
            "--branch", branch, "--commit", sha, "--limit", "20",
            "--json", "headSha,status,conclusion,url,displayTitle"))
        if not rows:
            raise RuntimeError(f"No {workflow} result for {sha[:12]}. Run the workflow on {branch}.")
        latest = rows[0]
        if (latest["headSha"] != sha or latest["status"] != "completed"
                or latest["conclusion"] != "success"):
            raise RuntimeError(f"{workflow} is not green for this commit: {latest['url']}")
        if workflow == "endurance.yml":
            duration = re.fullmatch(r"Endurance (\d+) minutes", latest["displayTitle"])
            if not duration or int(duration[1]) < 15:
                raise RuntimeError("Release requires at least 15 minutes of endurance: " + latest["url"])
        print(f"Passed: {workflow} — {latest['url']}")


def release(bump):
    # Validate before doing any network or publishing operations.
    next_version([], bump)
    if runraft.run("git", "status", "--porcelain").strip():
        raise RuntimeError("Commit or remove local changes before releasing.")
    repo = runraft.repo_name()
    details = json.loads(runraft.gh_read("api", "repos/" + repo))
    branch = details["default_branch"]
    current = runraft.run("git", "branch", "--show-current").strip()
    if current != branch:
        raise RuntimeError("Release from the default branch: " + branch)
    sha = runraft.run("git", "rev-parse", "HEAD").strip()
    remote_sha = runraft.gh_read("api", "repos/" + repo + "/commits/" + branch,
                                 "--jq", ".sha")
    if sha != remote_sha:
        raise RuntimeError("Local HEAD does not match the remote default branch.")
    tags = remote_tags(repo)
    tag = next_version(tags, bump)
    check_gates(repo, branch, sha)
    # Disallow a second stable version for an already released commit.
    existing = runraft.run("git", "ls-remote", "--tags", "origin").splitlines()
    for line in existing:
        target, ref = line.split()
        name = ref.removeprefix("refs/tags/").removesuffix("^{}")
        if target == sha and version_tuple(name) is not None:
            raise RuntimeError("Commit already tagged " + name +
                               ". If publication failed, finish that release instead.")
    print(f"Publishing {tag} from {sha}", flush=True)
    # A non-forced push cannot overwrite a tag pointing to a different commit.
    runraft.run("git", "push", "origin", sha + ":refs/tags/" + tag, capture=False)
    try:
        url = runraft.gh("release", "create", tag, "-R", repo, "--verify-tag",
                         "--title", "RunRaft " + tag, "--generate-notes")
    except (subprocess.SubprocessError, OSError):
        raise RuntimeError("Tag may exist but release creation failed. Check GitHub; if needed run "
                           f"gh release create {tag} -R {repo} --verify-tag --generate-notes.") from None
    print(url)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("bump", choices=["major", "minor", "patch"])
    args = parser.parse_args()
    try:
        release(args.bump)
    except (RuntimeError, ValueError, OSError, subprocess.SubprocessError) as exc:
        print("release:", exc, file=sys.stderr)
        sys.exit(1)
