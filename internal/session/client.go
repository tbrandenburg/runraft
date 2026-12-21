// Package session implements the single-session lifecycle
// helper (state in .runraft, GitHub workflow dispatch, Iroh SSH access).
package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	workflow     = "remote.yml"
	defaultName  = "runraft"
	reservedHelp = "NAME must be 1–32 lowercase letters, digits or hyphens, starting with a letter; all, ungrouped and localhost are reserved."
)

var (
	namePattern   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	originPattern = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([\w.-]+/[\w.-]+)$`)
	safeShell     = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)
)

// Session is the content of session.json (field order is stable).
type Session struct {
	ID        string `json:"id"`
	Repo      string `json:"repo"`
	Ref       string `json:"ref,omitempty"`
	Transport string `json:"transport,omitempty"`
	Minutes   int    `json:"minutes,omitempty"`
	RunID     int64  `json:"run_id,omitempty"`
}

// Client holds the paths and injectable collaborators for one session.
type Client struct {
	Root, State, Instance string
	// Transport is the shared iroh-ssh binary; empty means State/iroh-ssh.
	Transport    string
	Out, Err     io.Writer
	Run          Runner
	Sleep        func(time.Duration)
	Asset        func() (asset, digest string, err error)
	IrohBase     string
	ProbeTimeout time.Duration
	Exec         func(path string, argv []string, env []string) error
}

// New returns a Client for the default session in root/.runraft.
func New(root string) *Client {
	return &Client{Root: root, State: filepath.Join(root, ".runraft"), Instance: defaultName,
		Out: os.Stdout, Err: os.Stderr, Run: ExecRunner, Sleep: time.Sleep,
		IrohBase: irohBase, ProbeTimeout: 35 * time.Second, Exec: execProcess}
}

// ValidateName checks a named-instance identifier.
func ValidateName(name string) (string, error) {
	if !namePattern.MatchString(name) || name == "all" || name == "ungrouped" || name == "localhost" {
		return "", errors.New(reservedHelp)
	}
	return name, nil
}

// ForInstance switches the client to .runraft/instances/<name> and the
// shared transport binary, refusing unsafe parent directories.
func (c *Client) ForInstance(name string) error {
	if _, err := ValidateName(name); err != nil {
		return err
	}
	parent := filepath.Join(c.Root, ".runraft")
	if err := RequirePrivate(parent, true); err != nil {
		return err
	}
	if err := RequirePrivate(filepath.Join(parent, "instances"), true); err != nil {
		return err
	}
	c.Instance = name
	c.State = filepath.Join(parent, "instances", name)
	c.Transport = filepath.Join(parent, "iroh-ssh")
	return nil
}

func (c *Client) path(name string) string { return filepath.Join(c.State, name) }

func (c *Client) println(args ...any) { fmt.Fprintln(c.Out, args...) }

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// IsFile reports whether path is a regular file (following symlinks).
func IsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// IsDir reports whether path is a directory (following symlinks).
func IsDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// replaceFile writes data privately to tmp and renames it over final.
func replaceFile(tmp, final string, data []byte) error {
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, final)
}

func (c *Client) readSession() (*Session, error) {
	if !IsFile(c.path("session.json")) {
		return nil, errors.New("No local session. Run task up first.")
	}
	data, err := os.ReadFile(c.path("session.json"))
	if err != nil {
		return nil, err
	}
	var s Session
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (c *Client) saveSession(s *Session) error {
	data, err := marshal(s)
	if err != nil {
		return err
	}
	return replaceFile(c.path("session.tmp"), c.path("session.json"), data)
}

func (c *Client) repoName() (string, error) {
	out, err := c.Run(0, "git", "-C", c.Root, "remote", "get-url", "origin")
	if err != nil {
		return "", err
	}
	m := originPattern.FindStringSubmatch(strings.TrimSpace(out))
	if m == nil {
		return "", errors.New("origin must point to a github.com repository.")
	}
	return strings.TrimSuffix(m[1], ".git"), nil
}

// shellQuote quotes like POSIX shlex.quote.
func shellQuote(s string) string {
	if safeShell.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

func shellJoin(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = shellQuote(a)
	}
	return strings.Join(quoted, " ")
}
