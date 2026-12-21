// Package workspace prepares a trusted checkout for one-way transfer.
package workspace

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type Workspace struct {
	root, repo string
	Remote     string
	Relative   string
}

var errNoGit = errors.New("git was not found; install Git and make git available on PATH")

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return "", errNoGit
	}
	return strings.TrimSuffix(string(out), "\n"), err
}

// reason surfaces Git's own diagnostic, such as a broken configuration file.
func reason(err error) string {
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return strings.TrimSpace(string(exit.Stderr))
	}
	return "run git rev-parse --show-toplevel here to see why"
}

var github = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([\w.-]+/[\w.-]+)$`)

func origin(dir string) (string, error) {
	url, err := git(dir, "remote", "get-url", "origin")
	if errors.Is(err, errNoGit) {
		return "", err
	}
	match := github.FindStringSubmatch(url)
	if err != nil || match == nil {
		return "", fmt.Errorf("%s needs an origin remote on github.com (for example git remote add origin https://github.com/OWNER/REPO.git)", dir)
	}
	return strings.TrimSuffix(match[1], ".git"), nil
}

// Locate returns the canonical Git root of cwd and cwd relative to it.
func Locate(cwd string) (root, rel string, err error) {
	dir, err := filepath.Abs(cwd)
	if err != nil {
		return "", "", err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return "", "", err
	}
	root, err = git(dir, "rev-parse", "--show-toplevel")
	if errors.Is(err, errNoGit) {
		return "", "", err
	}
	if err != nil || !filepath.IsAbs(root) {
		return "", "", fmt.Errorf("%s is not an eligible Git checkout for GitHub Actions (%s)", dir, reason(err))
	}
	rel, err = filepath.Rel(root, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return "", "", fmt.Errorf("working directory outside the project")
	}
	return root, rel, nil
}

// eligible requires the checkout origin to match the controller repository.
func eligible(cwd, controller string) (root, rel, repo string, err error) {
	root, rel, err = Locate(cwd)
	if err != nil {
		return "", "", "", err
	}
	repo, err = origin(controller)
	if err != nil {
		return "", "", "", err
	}
	project, err := origin(root)
	if err != nil {
		return "", "", "", err
	}
	if !strings.EqualFold(repo, project) {
		return "", "", "", fmt.Errorf("workspace origin %s must match the controller repository %s", project, repo)
	}
	return root, rel, repo, nil
}

// Open must succeed before the caller provisions a runner.
func Open(cwd, controller string) (*Workspace, error) {
	root, rel, repo, err := eligible(cwd, controller)
	if err != nil {
		return nil, err
	}
	trusted, err := trustedRoots(root)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(trusted, root) {
		return nil, fmt.Errorf("untrusted workspace %s; review it, then run runraft trust in it", root)
	}
	return &Workspace{
		root: root, repo: repo, Relative: rel,
		Remote: fmt.Sprintf("workspaces/%x", sha256.Sum256([]byte(root))),
	}, nil
}
