// Package release publishes a tested commit as a Git tag and GitHub Release.
package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	version = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
	origin  = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([\w.-]+/[\w.-]+)$`)
	endure  = regexp.MustCompile(`^Endurance (\d+) minutes$`)
	gates   = []string{"test.yml", "integration.yml", "endurance.yml"}
)

// Runner executes a command and returns trimmed stdout. Tests replace it.
type Runner func(name string, args ...string) (string, error)

// Release holds the command runner and output stream.
type Release struct {
	Run   Runner
	Build Runner // long-timeout runner for go build; falls back to Run when nil
	Out   io.Writer
	Sleep func(time.Duration)
}

// New returns a Release that shells out to git and gh.
func New(out io.Writer) *Release {
	return &Release{Run: execRun, Build: execBuild, Out: out, Sleep: time.Sleep}
}

func execRun(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func parse(tag string) ([3]int, bool) {
	m := version.FindStringSubmatch(tag)
	var v [3]int
	if m == nil {
		return v, false
	}
	for i := range v {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// NextVersion returns the tag following the highest stable vX.Y.Z tag.
func NextVersion(tags []string, bump string) (string, error) {
	if bump != "major" && bump != "minor" && bump != "patch" {
		return "", errors.New("bump must be major, minor or patch")
	}
	var top [3]int
	for _, tag := range tags {
		v, ok := parse(tag)
		if !ok {
			continue
		}
		if v[0] > top[0] || v[0] == top[0] && (v[1] > top[1] || v[1] == top[1] && v[2] > top[2]) {
			top = v
		}
	}
	switch bump {
	case "major":
		top = [3]int{top[0] + 1, 0, 0}
	case "minor":
		top = [3]int{top[0], top[1] + 1, 0}
	default:
		top[2]++
	}
	return fmt.Sprintf("v%d.%d.%d", top[0], top[1], top[2]), nil
}

// ghRead retries reads only; a mutation can succeed even if its response is lost.
func (r *Release) ghRead(args ...string) (string, error) {
	var err error
	var out string
	for attempt := 0; attempt < 3; attempt++ {
		if out, err = r.Run("gh", args...); err == nil {
			return out, nil
		}
		if attempt < 2 {
			r.Sleep(time.Duration(1<<attempt) * time.Second)
		}
	}
	return "", err
}

func (r *Release) repoName() (string, error) {
	url, err := r.Run("git", "remote", "get-url", "origin")
	if err != nil {
		return "", err
	}
	m := origin.FindStringSubmatch(url)
	if m == nil {
		return "", errors.New("origin must point to a github.com repository.")
	}
	return strings.TrimSuffix(m[1], ".git"), nil
}

type gateRun struct {
	HeadSha      string `json:"headSha"`
	Status       string `json:"status"`
	Conclusion   string `json:"conclusion"`
	URL          string `json:"url"`
	DisplayTitle string `json:"displayTitle"`
}

// CheckGates requires green workflow runs for sha, with 15+ minutes of endurance.
func (r *Release) CheckGates(repo, branch, sha string) error {
	for _, workflow := range gates {
		raw, err := r.ghRead("run", "list", "-R", repo, "--workflow", workflow,
			"--branch", branch, "--commit", sha, "--limit", "20",
			"--json", "headSha,status,conclusion,url,displayTitle")
		if err != nil {
			return err
		}
		var rows []gateRun
		if err := json.Unmarshal([]byte(raw), &rows); err != nil {
			return err
		}
		if len(rows) == 0 {
			return fmt.Errorf("No %s result for %.12s. Run the workflow on %s.", workflow, sha, branch)
		}
		latest := rows[0]
		if latest.HeadSha != sha || latest.Status != "completed" || latest.Conclusion != "success" {
			return fmt.Errorf("%s is not green for this commit: %s", workflow, latest.URL)
		}
		if workflow == "endurance.yml" {
			m := endure.FindStringSubmatch(latest.DisplayTitle)
			if m == nil {
				return errors.New("Release requires at least 15 minutes of endurance: " + latest.URL)
			}
			if n, _ := strconv.Atoi(m[1]); n < 15 {
				return errors.New("Release requires at least 15 minutes of endurance: " + latest.URL)
			}
		}
		fmt.Fprintf(r.Out, "Passed: %s — %s\n", workflow, latest.URL)
	}
	return nil
}

// Publish tags HEAD of the default branch and creates a GitHub Release.
func (r *Release) Publish(bump string) error {
	if _, err := NextVersion(nil, bump); err != nil {
		return err
	}
	status, err := r.Run("git", "status", "--porcelain")
	if err != nil {
		return err
	}
	if status != "" {
		return errors.New("Commit or remove local changes before releasing.")
	}
	repo, err := r.repoName()
	if err != nil {
		return err
	}
	raw, err := r.ghRead("api", "repos/"+repo)
	if err != nil {
		return err
	}
	var details struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := json.Unmarshal([]byte(raw), &details); err != nil {
		return err
	}
	branch := details.DefaultBranch
	current, err := r.Run("git", "branch", "--show-current")
	if err != nil {
		return err
	}
	if current != branch {
		return errors.New("Release from the default branch: " + branch)
	}
	sha, err := r.Run("git", "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	remote, err := r.ghRead("api", "repos/"+repo+"/commits/"+branch, "--jq", ".sha")
	if err != nil {
		return err
	}
	if sha != remote {
		return errors.New("Local HEAD does not match the remote default branch.")
	}
	rows, err := r.ghRead("api", "--paginate", "repos/"+repo+"/tags", "--jq", ".[].name")
	if err != nil {
		return err
	}
	tag, err := NextVersion(strings.Fields(rows), bump)
	if err != nil {
		return err
	}
	if err := r.CheckGates(repo, branch, sha); err != nil {
		return err
	}
	existing, err := r.Run("git", "ls-remote", "--tags", "origin")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(existing, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(f[1], "refs/tags/"), "^{}")
		if _, ok := parse(name); ok && f[0] == sha {
			return errors.New("Commit already tagged " + name + ". If publication failed, finish that release instead.")
		}
	}
	fmt.Fprintf(r.Out, "Publishing %s from %s\n", tag, sha)
	dir, err := os.MkdirTemp("", "runraft-release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	// Build before tagging so a build failure leaves no tag behind.
	assets, err := r.buildAssets(dir)
	if err != nil {
		return fmt.Errorf("build release binary: %w", err)
	}
	// A non-forced push cannot overwrite a tag pointing to a different commit.
	if _, err := r.Run("git", "push", "origin", sha+":refs/tags/"+tag); err != nil {
		return err
	}
	args := append([]string{"release", "create", tag, "-R", repo, "--verify-tag",
		"--title", "RunRaft " + tag, "--generate-notes"}, assets...)
	url, err := r.Run("gh", args...)
	if err != nil {
		return fmt.Errorf("Tag may exist but release creation failed. Check GitHub; if needed run gh release create %s -R %s --verify-tag --generate-notes.", tag, repo)
	}
	fmt.Fprintln(r.Out, url)
	return nil
}
