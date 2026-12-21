package session

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

var commands = map[string]bool{"up": true, "ensure": true, "status": true, "down": true,
	"ssh": true, "exec": true, "inventory": true, "install-iroh": true}

func parseInt(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid literal for int() with base 10: '%s'", s)
	}
	return n, nil
}

// Main runs the worker command line: [--instance NAME] COMMAND [ARGS...].
// It returns the process exit code.
func (c *Client) Main(argv []string) int {
	syscall.Umask(0o077)
	var instance *string
	if len(argv) >= 2 && argv[0] == "--instance" {
		instance, argv = &argv[1], argv[2:]
	}
	if len(argv) == 0 || !commands[argv[0]] {
		fmt.Fprintln(c.Err, "usage: runraft [--instance NAME] {up,ensure,status,down,ssh,exec,inventory,install-iroh} ...")
		return 2
	}
	command, args := argv[0], argv[1:]
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	err := c.dispatch(instance, command, args)
	if err == nil {
		return 0
	}
	fmt.Fprintln(c.Err, "runraft:", err)
	if exists(c.path("session.json")) {
		fmt.Fprintln(c.Err, "Local session retained; check task status / task up / task down.")
	}
	return 1
}

func (c *Client) dispatch(instance *string, command string, args []string) error {
	if instance != nil {
		if err := c.ForInstance(*instance); err != nil {
			return err
		}
	}
	if command == "install-iroh" {
		if len(args) != 1 {
			return errors.New("install-iroh requires a destination path.")
		}
		return c.InstallIroh(args[0])
	}
	if err := c.AuditState(); err != nil {
		return err
	}
	switch command {
	case "up":
		minutes := 60
		if len(args) > 0 {
			n, err := parseInt(args[0])
			if err != nil {
				return err
			}
			minutes = n
		}
		return c.Up(minutes)
	case "ensure":
		if len(args) == 0 {
			return errors.New("ensure requires a timeout in minutes.")
		}
		n, err := parseInt(args[0])
		if err != nil {
			return err
		}
		return c.Ensure(n)
	case "status":
		return c.Status()
	case "down":
		return c.Down()
	case "inventory":
		if !IsFile(c.path("inventory.json")) || !IsFile(c.path("ready")) {
			return errors.New("No ready inventory. Run task up.")
		}
		if _, err := ControlDirectory(); err != nil {
			return err
		}
		c.println(c.path("inventory.json"))
		return nil
	}
	return c.connect(command, args)
}

func (c *Client) connect(command string, args []string) error {
	if !IsFile(c.path("ssh_config")) || !IsFile(c.path("ready")) {
		return errors.New("No ready SSH configuration. Run task up.")
	}
	if command == "exec" {
		if len(args) == 0 {
			return errors.New("Supply a remote command, e.g. task exec -- uname -a")
		}
		args = []string{shellJoin(args)}
	}
	path, err := exec.LookPath("ssh")
	if err != nil {
		return err
	}
	argv := append([]string{"ssh", "-F", c.path("ssh_config"), "runraft"}, args...)
	return c.Exec(path, argv, os.Environ())
}

// Connect opens ssh or runs a remote command on a ready session; a leading
// "--" in args is dropped like in Main.
func (c *Client) Connect(command string, args []string) error {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	return c.connect(command, args)
}
