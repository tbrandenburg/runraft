package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

var installHints = map[string]string{
	"gh":         "Install the GitHub CLI (https://cli.github.com), then run gh auth login.",
	"git":        "Install Git and make it available on PATH.",
	"ssh":        "Install an OpenSSH client (for example apt install openssh-client).",
	"ssh-keygen": "Install an OpenSSH client (for example apt install openssh-client).",
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return hex.EncodeToString(b), nil
}

func ghAuthenticated() error {
	if os.Getenv("GH_TOKEN") != "" || os.Getenv("GITHUB_TOKEN") != "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := exec.CommandContext(ctx, "gh", "auth", "status", "--hostname", "github.com").Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return errors.New("GitHub authentication missing. Run gh auth login (or set GH_TOKEN/GITHUB_TOKEN), then retry.")
	}
	return err
}

// Up reconnects to an existing session or dispatches a new worker.
func (c *Client) Up(minutes int) error {
	if minutes < 5 || minutes > 360 {
		return errors.New("TIMEOUT must be between 5 and 360 minutes.")
	}
	for _, name := range []string{"gh", "git", "ssh", "ssh-keygen"} {
		if _, err := exec.LookPath(name); err != nil {
			return errors.New("Missing prerequisite: " + name + ". " + installHints[name])
		}
	}
	if exists(c.State) {
		if !IsFile(c.path("session.json")) {
			return errors.New("Incomplete local state. Check .runraft before proceeding.")
		}
		s, err := c.readSession()
		if err != nil {
			return err
		}
		c.println("[" + c.Instance + "] Reconnecting to the existing session; original lifetime is unchanged.")
		return c.WaitReady(s)
	}
	if err := ghAuthenticated(); err != nil {
		return err
	}
	s, public, err := c.dispatchPrep(minutes)
	if err != nil {
		return err
	}
	c.println("[" + c.Instance + "] Starting a new worker for " + s.Repo + " (" + strconv.Itoa(minutes) + " min)...")
	if _, err := c.gh("workflow", "run", workflow, "-R", s.Repo, "--ref", s.Ref,
		"-f", "session="+s.ID, "-f", "public_key="+public, "-f", "minutes="+strconv.Itoa(minutes)); err != nil {
		return err
	}
	return c.WaitReady(s)
}

// dispatchPrep validates the repository, creates local state and a key.
func (c *Client) dispatchPrep(minutes int) (*Session, string, error) {
	repo, err := c.repoName()
	if err != nil {
		return nil, "", err
	}
	// REST also works with the short-lived GITHUB_TOKEN in a controller job.
	out, err := c.ghRead("api", "repos/"+repo)
	if err != nil {
		return nil, "", err
	}
	var details struct {
		FullName      string `json:"full_name"`
		DefaultBranch string `json:"default_branch"`
		Permissions   *struct {
			Push bool `json:"push"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(out), &details); err != nil {
		return nil, "", err
	}
	if details.Permissions != nil && !details.Permissions.Push &&
		(os.Getenv("GITHUB_ACTIONS") != "true" || !strings.EqualFold(os.Getenv("GITHUB_REPOSITORY"), repo)) {
		return nil, "", errors.New("Workflow dispatch requires write access. Run gh repo fork tbrandenburg/runraft --clone in another directory, then task up in your fork.")
	}
	// New forks may have workflows disabled by default.
	out, err = c.ghRead("api", "repos/"+details.FullName+"/actions/workflows/"+workflow)
	if err != nil {
		return nil, "", err
	}
	var wf struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal([]byte(out), &wf); err != nil {
		return nil, "", err
	}
	if wf.State != "active" {
		if _, err := c.gh("workflow", "enable", workflow, "-R", details.FullName); err != nil {
			return nil, "", err
		}
	}
	id, err := newID()
	if err != nil {
		return nil, "", err
	}
	s := &Session{ID: id, Repo: details.FullName, Ref: details.DefaultBranch, Transport: "iroh", Minutes: minutes}
	if err := os.Mkdir(c.State, 0o700); err != nil {
		return nil, "", err
	}
	public, err := c.initState(s)
	if err != nil {
		// No dispatch has happened yet; clean incomplete local state.
		return nil, "", errors.Join(err, os.RemoveAll(c.State))
	}
	return s, public, nil
}

func (c *Client) initState(s *Session) (string, error) {
	if c.Transport == "" {
		if err := c.InstallIroh(c.path("iroh-ssh")); err != nil {
			return "", err
		}
	}
	if _, err := c.Run(0, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "runraft-"+s.ID,
		"-f", c.path("id_ed25519")); err != nil {
		return "", err
	}
	pub, err := os.ReadFile(c.path("id_ed25519.pub"))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(pub)), c.saveSession(s)
}
