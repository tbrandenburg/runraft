// RunRaft delegates lifecycle commands to the checkout that installed it.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func launch(binary string, args []string) error {
	path, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return err
	}
	controller := filepath.Join(filepath.Dir(path), "scripts", "instances.py")
	if info, err := os.Stat(controller); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("missing %s; run task install from the RunRaft checkout", controller)
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		return fmt.Errorf("install Python 3.9+ and make python3 available on PATH: %w", err)
	}

	// Replace the process so SSH inherits the terminal, signals and exit status.
	return syscall.Exec(python, append([]string{python, controller}, args...), os.Environ())
}

func main() {
	binary, err := os.Executable()
	if err == nil {
		err = launch(binary, os.Args[1:])
	}
	fmt.Fprintln(os.Stderr, "runraft:", err)
	os.Exit(1)
}
