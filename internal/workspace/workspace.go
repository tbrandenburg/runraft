// Package workspace prepares a trusted checkout for one-way transfer.
package workspace

import (
	"crypto/sha256"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type Workspace struct {
	root, repo string
	Remote     string
	Relative   string
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return strings.TrimSuffix(string(out), "\n"), err
}

var github = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([\w.-]+/[\w.-]+)$`)

func origin(dir string) (string, error) {
	url, err := git(dir, "remote", "get-url", "origin")
	match := github.FindStringSubmatch(url)
	if err != nil || match == nil {
		return "", fmt.Errorf("expected a GitHub origin in %s", dir)
	}
	return strings.TrimSuffix(match[1], ".git"), nil
}

// Open must succeed before the caller provisions a runner.
func Open(cwd, controller string) (*Workspace, error) {
	dir, err := filepath.Abs(cwd)
	if err != nil {
		return nil, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	root, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil || !filepath.IsAbs(root) {
		return nil, fmt.Errorf("%s is not an eligible Git checkout for GitHub Actions", dir)
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("working directory outside the project")
	}
	repo, err := origin(controller)
	if err != nil {
		return nil, err
	}
	project, err := origin(root)
	if err != nil || !strings.EqualFold(repo, project) {
		return nil, fmt.Errorf("workspace origin must match the controller repository %s", repo)
	}
	// Read only user configuration. A checkout must not grant itself trust.
	trusted, err := git(root, "config", "--global", "--null", "--get-all", "runraft.trustedRoot")
	for _, path := range strings.Split(trusted, "\x00") {
		if err == nil && path == root {
			return &Workspace{
				root: root, repo: repo, Relative: rel,
				Remote: fmt.Sprintf("workspaces/%x", sha256.Sum256([]byte(root))),
			}, nil
		}
	}
	return nil, fmt.Errorf("untrusted workspace %s; review it, then run git config --global --add runraft.trustedRoot \"$(git rev-parse --show-toplevel)\"", root)
}
