// Package instances manages project-scoped named
// sessions on top of internal/session.
package instances

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"

	"github.com/tbrandenburg/runraft/internal/session"
)

const (
	Default      = "runraft"
	MaxInstances = 5
)

// Manager runs named-session commands for the checkout at Root.
type Manager struct {
	Root     string
	Out, Err io.Writer
	// Verify, Worker and Exec replace the transport check, the per-instance
	// lifecycle worker and the final ssh process; nil means the real ones.
	Verify func(install bool) error
	Worker func(name, command string, args []string, out, errw io.Writer) int
	Exec   func(path string, argv []string, env []string) error
}

func New(root string) *Manager { return &Manager{Root: root, Out: os.Stdout, Err: os.Stderr} }

func (m *Manager) client(out, errw io.Writer) *session.Client {
	c := session.New(m.Root)
	c.Out, c.Err = out, errw
	if m.Exec != nil {
		c.Exec = m.Exec
	}
	return c
}

// RequestedNames expands NAME and COUNT into instance names.
func RequestedNames(name string, count int) ([]string, error) {
	if count < 1 || count > MaxInstances {
		return nil, fmt.Errorf("COUNT must be 1..%d", MaxInstances)
	}
	if name != "" {
		if _, err := session.ValidateName(name); err != nil {
			return nil, err
		}
	}
	if count == 1 {
		return []string{cmp(name, Default)}, nil
	}
	names := make([]string, count)
	for i := range names {
		generated, err := session.ValidateName(cmp(name, "node") + "-" + strconv.Itoa(i+1))
		if err != nil {
			return nil, err
		}
		names[i] = generated
	}
	return names, nil
}

func cmp(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// Run executes one command line and returns its error; the caller prints it.
func (m *Manager) Run(argv []string) error {
	syscall.Umask(0o077)
	o, err := parse(argv)
	if err != nil {
		return err
	}
	ensure := o.command == "ensure"
	if ensure {
		o.command = "up"
	}
	if o.name != "" {
		if _, err := session.ValidateName(o.name); err != nil {
			return err
		}
	}
	switch {
	case o.all == "true" && (o.name != "" || o.command != "down"):
		return errors.New("ALL=true is only for down, without NAME")
	case o.command != "exec" && len(o.args) > 0:
		return errors.New("Only exec accepts remote command arguments")
	case o.command != "up" && (o.count != 1 || o.timeout != 60):
		return errors.New("COUNT and TIMEOUT apply only to up")
	case o.command == "exec" && len(o.args) == 0:
		return errors.New("Supply a remote command, e.g. task exec -- uname -a")
	}
	name := cmp(o.name, Default)
	var targets []string
	if o.command == "up" {
		if targets, err = RequestedNames(o.name, o.count); err != nil {
			return err
		}
		if o.timeout < 5 || o.timeout > 360 {
			return errors.New("TIMEOUT must be between 5 and 360 minutes")
		}
	}
	verb := o.command
	if ensure {
		verb = "ensure"
	}
	return m.locked(o, name, targets, verb)
}

func (m *Manager) locked(o *options, name string, targets []string, verb string) error {
	connect := false
	err := m.withLock(o.command == "up", func(exists bool) error {
		var names []string
		if exists {
			var err error
			if names, err = m.managedNames(); err != nil {
				return err
			}
		}
		switch o.command {
		case "up":
			return m.up(names, targets, verb, o.timeout)
		case "down":
			return m.down(o, name, names, exists)
		case "status":
			selected := names
			if o.name != "" {
				selected = nil
				if slices.Contains(names, name) {
					selected = []string{name}
				}
			}
			if len(selected) == 0 {
				fmt.Fprintln(m.Out, "No managed instances.")
				return nil
			}
			return exit(m.batch(selected, "status"))
		case "inventory":
			return m.printInventory(o, name, names)
		}
		if !slices.Contains(names, name) {
			return errors.New("Unknown instance: " + name + ". Run task up NAME=" + name)
		}
		connect = true
		return m.verifyTransport(false)
	})
	if err != nil || !connect {
		return err
	}
	// The lifecycle lock is not held during an interactive shell.
	c := m.client(m.Out, m.Err)
	if err := c.ForInstance(name); err != nil {
		return err
	}
	err = c.AuditState()
	if err == nil {
		err = c.Connect(o.command, o.args)
	}
	var exited *exec.ExitError
	if err != nil && !errors.As(err, &exited) && session.IsFile(filepath.Join(c.State, "session.json")) {
		fmt.Fprintln(m.Err, "Local session retained; check task status / task up / task down.")
	}
	return err
}

// exit turns a worker exit code into an error that makes the CLI exit 1
// without an extra message (workers already printed their own).
func exit(code int) error {
	if code == 0 {
		return nil
	}
	return ErrReported
}

// ErrReported means the failure was already printed; exit non-zero silently.
var ErrReported = errors.New("failed; see the output above")

func (m *Manager) up(names, targets []string, verb string, timeout int) error {
	merged := slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(names), targets...))))
	if len(merged) > MaxInstances {
		return fmt.Errorf("At most %d tracked instances per checkout. Stop unused instances first.", MaxInstances)
	}
	if err := m.verifyTransport(true); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(m.base(), "inventory.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return exit(m.batch(targets, verb, strconv.Itoa(timeout)))
}

func (m *Manager) down(o *options, name string, names []string, exists bool) error {
	if exists {
		if err := os.Remove(filepath.Join(m.base(), "inventory.json")); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	selected := names
	if o.all != "true" {
		selected = nil
		if slices.Contains(names, name) {
			selected = []string{name}
		}
	}
	if len(selected) == 0 {
		fmt.Fprintln(m.Out, "Already stopped.")
		return nil
	}
	return exit(m.batch(selected, "down"))
}

func (m *Manager) printInventory(o *options, name string, names []string) error {
	if o.name != "" && !slices.Contains(names, name) {
		return errors.New("Unknown instance: " + name)
	}
	selected := names
	if o.name != "" {
		selected = []string{name}
	}
	if len(selected) == 0 {
		return errors.New("No ready instances. Run task up first.")
	}
	if err := m.verifyTransport(false); err != nil {
		return err
	}
	path, err := m.inventory(selected, o.name != "")
	if err == nil {
		fmt.Fprintln(m.Out, path)
	}
	return err
}
