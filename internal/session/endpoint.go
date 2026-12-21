package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	hostPattern    = regexp.MustCompile(`^[a-f0-9]{64}$`)
	hostKeyPattern = regexp.MustCompile(`^ssh-ed25519 [A-Za-z0-9+/]+={0,2}$`)
)

// Endpoint is the untrusted endpoint.json artifact. Numeric fields stay raw
// so type confusion (for example port "22") is rejected, not coerced.
type Endpoint struct {
	Attempt   json.RawMessage `json:"attempt,omitempty"`
	Host      string          `json:"host"`
	HostKey   string          `json:"host_key"`
	Port      json.RawMessage `json:"port"`
	RunID     json.RawMessage `json:"run_id"`
	Session   string          `json:"session"`
	Transport string          `json:"transport"`
	User      string          `json:"user"`
}

// ParseEndpoint decodes endpoint.json content.
func ParseEndpoint(data []byte) (Endpoint, error) {
	var e Endpoint
	return e, json.Unmarshal(data, &e)
}

func rawText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return "None"
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

// Validate rejects metadata that does not belong to this session/run.
func (e Endpoint) Validate(s *Session) error {
	if e.Session != s.ID || rawText(e.RunID) != strconv.FormatInt(s.RunID, 10) {
		return errors.New("Artifact does not match this session/run.")
	}
	if len(e.Attempt) > 0 && string(e.Attempt) != "1" {
		return errors.New("Replayed target workflow; start a new session.")
	}
	if e.User != "runner" {
		return errors.New("Unexpected SSH user.")
	}
	if e.Transport != "iroh" {
		return errors.New("Unsupported transport.")
	}
	if !hostPattern.MatchString(e.Host) || string(e.Port) != "22" {
		return errors.New("Invalid Iroh endpoint.")
	}
	if !hostKeyPattern.MatchString(e.HostKey) {
		return errors.New("Invalid SSH host key.")
	}
	return nil
}

func sshQuote(path string) (string, error) {
	if strings.ContainsAny(path, "\r\n") {
		return "", errors.New("Unsupported newline in repository path.")
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%")
	return `"` + r.Replace(path) + `"`, nil
}

// Host is one Ansible inventory host.
type Host struct {
	Host          string `json:"ansible_host"`
	User          string `json:"ansible_user"`
	Connection    string `json:"ansible_connection"`
	Become        bool   `json:"ansible_become"`
	SSHArgs       string `json:"ansible_ssh_args"`
	ControlDir    string `json:"ansible_control_path_dir"`
	ControlPath   string `json:"ansible_control_path"`
	SSHTimeout    int    `json:"ansible_ssh_timeout"`
	Python        string `json:"ansible_python_interpreter"`
	SSHCommonArgs string `json:"ansible_ssh_common_args"`
}

// InventoryAll is the "all" group of an inventory.json file.
type InventoryAll struct {
	Hosts map[string]Host `json:"hosts"`
}

// Inventory is the content of inventory.json.
type Inventory struct {
	All InventoryAll `json:"all"`
}

func (c *Client) configure(e Endpoint, s *Session) error {
	if err := e.Validate(s); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	alias := "runraft-" + s.ID
	if err := os.WriteFile(c.path("known_hosts"), []byte(alias+" "+e.HostKey+"\n"), 0o600); err != nil {
		return err
	}
	config := c.path("ssh_config")
	identity, err := sshQuote(c.path("id_ed25519"))
	if err != nil {
		return err
	}
	known, err := sshQuote(c.path("known_hosts"))
	if err != nil {
		return err
	}
	transport := c.Transport
	if transport == "" {
		transport = c.path("iroh-ssh")
	}
	proxy := strings.ReplaceAll(shellQuote(transport), "%", "%%")
	lines := []string{"Host runraft", "  ProxyCommand " + proxy + " proxy %h",
		"  HostName " + e.Host, "  Port 22", "  User runner", "  HostKeyAlias " + alias,
		"  IdentityFile " + identity, "  UserKnownHostsFile " + known,
		"  GlobalKnownHostsFile /dev/null", "  StrictHostKeyChecking yes",
		"  IdentitiesOnly yes", "  IdentityAgent none", "  ForwardAgent no",
		"  BatchMode yes", "  PasswordAuthentication no",
		"  ConnectTimeout 25", "  ServerAliveInterval 20", "  ServerAliveCountMax 3",
		"  HostKeyAlgorithms ssh-ed25519", ""}
	if err := os.WriteFile(config, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		return err
	}
	inventory := Inventory{All: InventoryAll{Hosts: map[string]Host{c.Instance: {
		Host: "runraft", User: "runner", Connection: "ssh", Become: true,
		// A session-specific socket prevents sharing a master with another checkout or VM.
		SSHArgs:       "-o ControlMaster=auto -o ControlPersist=60s",
		ControlDir:    filepath.Join(home, ".runraft-cp"),
		ControlPath:   "%(directory)s/runraft-" + s.ID,
		SSHTimeout:    45,
		Python:        "/usr/bin/python3",
		SSHCommonArgs: "-F " + shellQuote(config)}}}}
	data, err := marshal(inventory)
	if err != nil {
		return err
	}
	return os.WriteFile(c.path("inventory.json"), data, 0o600)
}

func (c *Client) pinEndpoint(e Endpoint, s *Session) error {
	if err := e.Validate(s); err != nil {
		return err
	}
	pin := c.path("endpoint.json")
	current, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(pin); err == nil {
		previous, err := ParseEndpoint(old)
		if err != nil {
			return err
		}
		again, err := json.Marshal(previous)
		if err != nil {
			return err
		}
		if !bytes.Equal(again, current) {
			return errors.New("Endpoint or host key changed; refusing to replace trusted metadata.")
		}
	} else if errors.Is(err, os.ErrNotExist) {
		if err := replaceFile(c.path("endpoint.tmp"), pin, append(current, '\n')); err != nil {
			return err
		}
	} else {
		return err
	}
	return c.configure(e, s)
}
