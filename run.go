package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/tbrandenburg/runraft/internal/workspace"
)

func run(python, controller string, args []string) error {
	name := "runraft"
	if len(args) >= 2 && args[0] == "--name" {
		name, args = args[1], args[2:]
	}
	if name == "" || len(args) < 2 || args[0] != "--" || args[1] == "" {
		return fmt.Errorf("usage: runraft run [--name NAME] -- COMMAND [ARG...]")
	}
	root := filepath.Dir(filepath.Dir(controller))
	ws, err := workspace.Open(".", root)
	if err != nil {
		return err
	}
	if _, err := exec.LookPath("rsync"); err != nil {
		return fmt.Errorf("rsync not found; install rsync 3.2.3+ (for example apt install rsync or brew install rsync) before running remote commands: %w", err)
	}

	// Keep the lock outside the ephemeral session so expiry cannot replace it.
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(cache, "runraft")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	key := sha256.Sum256([]byte(root + "\x00" + name + "\x00" + ws.Remote))
	lock, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf("%x.lock", key)), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}

	// Trust can change while queued or while a worker is starting.
	recheck := func() error {
		current, err := workspace.Open(".", root)
		if err != nil {
			return err
		}
		if *current != *ws {
			return fmt.Errorf("workspace changed during preparation; retry the command")
		}
		return nil
	}
	if err := recheck(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Preparing worker %s (reusing it if ready, otherwise starting one)...\n", name)
	ensure := exec.Command(python, controller, "--name", name, "ensure")
	ensure.Stdout, ensure.Stderr = os.Stderr, os.Stderr
	if err := ensure.Run(); err != nil {
		return fmt.Errorf("prepare worker: %w", err)
	}
	instance := filepath.Join(root, ".runraft", "instances", name)
	if err := recheck(); err != nil {
		return err
	}
	count, err := ws.Sync(instance)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Synced %d files to %s.\n", count, name)

	// The controller quotes each argument for SSH. Pass user data only as
	// positional parameters to the fixed shell program.
	remote := []string{controller, "--name", name, "exec", "sh", "-c",
		`cd "$1" && shift && exec "$@"`, "runraft", filepath.Join(ws.Remote, ws.Relative)}
	cmd := exec.Command(python, append(remote, args[1:]...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupt)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case sig := <-interrupt:
			_ = cmd.Process.Signal(sig)
		case err := <-done:
			return err
		}
	}
}
