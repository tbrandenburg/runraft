package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Runner runs a command (timeout 0 = none) and returns its stdout.
type Runner func(timeout time.Duration, name string, args ...string) (string, error)

// CommandError reports a failed or timed-out command.
type CommandError struct {
	Cmd     string
	Code    int
	Timeout bool
}

func (e *CommandError) Error() string {
	if e.Timeout {
		return fmt.Sprintf("Command '%s' timed out", e.Cmd)
	}
	return fmt.Sprintf("Command '%s' returned non-zero exit status %d.", e.Cmd, e.Code)
}

// ExecRunner is the default Runner; stderr is passed through.
func ExecRunner(timeout time.Duration, name string, args ...string) (string, error) {
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	if err == nil {
		return out.String(), nil
	}
	label := strings.Join(append([]string{name}, args...), " ")
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out.String(), &CommandError{Cmd: label, Timeout: true}
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out.String(), &CommandError{Cmd: label, Code: exit.ExitCode()}
	}
	return "", err
}

func isCommandError(err error) bool {
	var ce *CommandError
	return errors.As(err, &ce)
}

func (c *Client) gh(args ...string) (string, error) {
	out, err := c.Run(30*time.Second, "gh", args...)
	return strings.TrimSpace(out), err
}

// ghRead retries reads only. A dispatch can succeed even if its response is lost.
func (c *Client) ghRead(args ...string) (string, error) {
	for attempt := 0; ; attempt++ {
		out, err := c.gh(args...)
		if err == nil || !isCommandError(err) || attempt == 2 {
			return out, err
		}
		c.Sleep(time.Duration(1<<attempt) * time.Second)
	}
}

func execProcess(path string, argv []string, env []string) error {
	return syscall.Exec(path, argv, env)
}
