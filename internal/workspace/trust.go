package workspace

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
)

const key = "runraft.trustedRoot"

// Only user-level configuration counts. A checkout must not grant itself trust.
func config(dir string, args ...string) (string, error) {
	return git(dir, append([]string{"config", "--global"}, args...)...)
}

func exitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}

// trustedRoots treats git config exit 1 as "no entries" and anything else as an error.
func trustedRoots(dir string) ([]string, error) {
	out, err := config(dir, "--null", "--get-all", key)
	if err != nil && exitCode(err) != 1 {
		return nil, configError(err)
	}
	if out == "" {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(out, "\x00"), "\x00"), nil
}

func configError(err error) error {
	if errors.Is(err, errNoGit) {
		return err
	}
	return fmt.Errorf("cannot read or write your user Git configuration: %w", err)
}

const revokeNote = "Revoking stops future syncs; files already sent to a worker are not erased."

// Trust records the exact checkout root once. It never contacts GitHub or a worker.
func Trust(out io.Writer, cwd, controller string) error {
	root, _, _, err := eligible(cwd, controller)
	if err != nil {
		return err
	}
	trusted, err := trustedRoots(root)
	if err != nil {
		return err
	}
	count := 0
	for _, path := range trusted {
		if path == root {
			count++
		}
	}
	if count != 1 {
		if count > 1 {
			if err := unset(root); err != nil {
				return err
			}
		}
		if _, err := config(root, "--add", key, root); err != nil {
			return configError(err)
		}
	}
	fmt.Fprintf(out, "Trusted %s for remote runs.\nRevoke with: runraft untrust\n", root)
	return nil
}

func unset(root string) error {
	_, err := config(root, "--fixed-value", "--unset-all", key, root)
	if err != nil && exitCode(err) != 5 {
		return configError(err)
	}
	return nil
}

// Untrust works even if the origin has since changed.
func Untrust(out io.Writer, cwd string) error {
	root, _, err := Locate(cwd)
	if err != nil {
		return err
	}
	trusted, err := trustedRoots(root)
	if err != nil {
		return err
	}
	if !slices.Contains(trusted, root) {
		fmt.Fprintf(out, "%s was not trusted; nothing changed.\n", root)
		return nil
	}
	if err := unset(root); err != nil {
		return err
	}
	fmt.Fprintf(out, "Untrusted %s. %s\n", root, revokeNote)
	return nil
}
