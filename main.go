// RunRaft manages remote worker sessions for the checkout that installed it.
package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/tbrandenburg/runraft/internal/instances"
	"github.com/tbrandenburg/runraft/internal/release"
	"github.com/tbrandenburg/runraft/internal/session"
	"github.com/tbrandenburg/runraft/internal/workspace"
)

//go:embed skills/runraft/SKILL.md
var skillText string

func launch(binary string, args []string) error {
	if len(args) > 0 && args[0] == "skill" {
		if len(args) != 1 {
			return fmt.Errorf("usage: runraft skill")
		}
		_, err := fmt.Print(skillText)
		return err
	}

	if len(args) > 0 && args[0] == "install-iroh" {
		if len(args) != 2 {
			return fmt.Errorf("usage: runraft install-iroh DEST")
		}
		return session.New(".").InstallIroh(args[1])
	}

	if len(args) > 0 && args[0] == "release" {
		if len(args) != 2 {
			return fmt.Errorf("usage: runraft release major|minor|patch")
		}
		return release.New(os.Stdout).Publish(args[1])
	}

	path, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return err
	}
	if len(args) > 0 && (args[0] == "trust" || args[0] == "untrust") {
		if len(args) != 1 {
			return fmt.Errorf("usage: runraft %s (run it inside the checkout)", args[0])
		}
		if args[0] == "untrust" {
			return workspace.Untrust(os.Stdout, ".")
		}
		return workspace.Trust(os.Stdout, ".", filepath.Dir(path))
	}
	root := filepath.Dir(path)
	if env := os.Getenv("RUNRAFT_ROOT"); env != "" {
		root = env
	}

	if len(args) > 0 && args[0] == "run" {
		return run(root, args[1:])
	}
	if len(args) >= 3 && args[0] == "--name" && args[2] == "run" {
		return run(root, append(args[:2:2], args[3:]...))
	}
	if len(args) == 1 && args[0] == "--help" {
		fmt.Println("runraft skill (print embedded agent instructions)")
		fmt.Println("runraft trust (authorize the current reviewed checkout for remote runs)")
		fmt.Println("runraft untrust (revoke that authorization; files already sent are not erased)")
		fmt.Println("runraft run [--name NAME] -- COMMAND [ARG...] (sync a trusted project and run remotely)")
		fmt.Println("runraft [--name NAME] [--count N] [--timeout MIN] [--all true|false] up|ensure|ssh|exec|inventory|status|down [ARG...]")
		return nil
	}

	// The final ssh replaces this process so it inherits the terminal, signals and exit status.
	m := instances.New(root)
	if skipTransportCheck {
		m.Verify = func(bool) error { return nil }
	}
	return m.Run(args)
}

func main() {
	binary, err := os.Executable()
	if err == nil {
		err = launch(binary, os.Args[1:])
	}
	if err == nil {
		return
	}
	if exit, ok := err.(*exec.ExitError); ok {
		if status := exit.Sys().(syscall.WaitStatus); status.Signaled() {
			os.Exit(128 + int(status.Signal()))
		}
		os.Exit(exit.ExitCode())
	}
	if err != instances.ErrReported {
		fmt.Fprintln(os.Stderr, "runraft:", err)
	}
	os.Exit(1)
}
