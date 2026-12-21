package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Ensure reuses a healthy worker. Only a confirmed, finished session is retired.
func (c *Client) Ensure(minutes int) error {
	if exists(c.State) {
		s, err := c.readSession()
		if err != nil {
			return err
		}
		repo, err := c.repoName()
		if err != nil {
			return err
		}
		if !strings.EqualFold(s.Repo, repo) {
			return errors.New("Existing session belongs to a different repository.")
		}
		id, err := c.findRun(s)
		if err != nil {
			return err
		}
		if id != 0 {
			info, err := c.view(s)
			if err != nil {
				return err
			}
			if info.Attempt != 1 {
				return errors.New("Replayed target workflow; check the session manually.")
			}
			if info.Status == "completed" {
				if info.Conclusion != "success" && info.Conclusion != "timed_out" {
					return errors.New("Session did not expire normally. Check status and run down.")
				}
				if err := c.Down(); err != nil {
					return err
				}
			} else if IsFile(c.path("ready")) && c.ProbeSSH() {
				c.println("[" + c.Instance + "] Reusing ready worker.")
				return nil
			}
		}
	}
	// Up reconnects to unresolved state without repeating the dispatch.
	return c.Up(minutes)
}

// Status prints the local and remote session state.
func (c *Client) Status() error {
	if !exists(c.State) {
		c.println("Stopped — run task up to start a session.")
		return nil
	}
	s, err := c.readSession()
	if err != nil {
		return err
	}
	c.println("Repository: " + s.Repo)
	c.println("Transport:  iroh")
	if s.Minutes != 0 {
		c.println("Lifetime:   " + strconv.Itoa(s.Minutes) + " minutes (including setup)")
	}
	id, err := c.findRun(s)
	if err != nil {
		return err
	}
	if id == 0 {
		c.println("State:      starting or dispatch not yet confirmed")
		c.println("Next:       task up to reconnect, or task down")
		return nil
	}
	info, err := c.view(s)
	if err != nil {
		return err
	}
	c.println("Workflow:   " + info.URL)
	switch {
	case info.Status == "completed":
		c.println("State:      ended (" + info.Conclusion + ")")
		c.println("Next:       task down, then task up")
	case info.Attempt != 1:
		c.println("State:      replayed workflow; not trusted")
		c.println("Next:       task down")
	case IsFile(c.path("ready")) && c.ProbeSSH():
		c.println("State:      ready (SSH verified)")
		c.println("Connect:    task ssh NAME=" + c.Instance)
	default:
		c.println("State:      " + info.Status + " (SSH not verified)")
		c.println("Next:       task up to reconnect")
	}
	return nil
}

func (c *Client) completed(s *Session) (bool, error) {
	info, err := c.view(s)
	return info.Status == "completed", err
}

func (c *Client) cancel(s *Session) error {
	if _, err := c.gh("run", "cancel", strconv.FormatInt(s.RunID, 10), "-R", s.Repo); err != nil {
		if !isCommandError(err) {
			return err
		}
		// Cancellation may have succeeded despite a lost response.
		done, err := c.completed(s)
		if err != nil {
			return err
		}
		if !done {
			fmt.Fprintln(c.Err, "Cancellation response uncertain; checking target status.")
		}
	}
	for range 30 {
		done, err := c.completed(s)
		if err != nil || done {
			return err
		}
		c.Sleep(2 * time.Second)
	}
	return errors.New("Cancellation requested, not yet confirmed. Retry task down.")
}

// Down cancels the run and removes local state.
func (c *Client) Down() error {
	if !exists(c.State) {
		c.println("Already stopped.")
		return nil
	}
	s, err := c.readSession()
	if err != nil {
		return err
	}
	found := false
	for range 6 {
		id, err := c.findRun(s)
		if err != nil {
			return err
		}
		if found = id != 0; found {
			break
		}
		c.Sleep(3 * time.Second)
	}
	if !found {
		return errors.New("Run not found. Check Actions before deleting .runraft manually.")
	}
	if done, err := c.completed(s); err != nil {
		return err
	} else if !done {
		if err := c.cancel(s); err != nil {
			return err
		}
	}
	c.closeMaster(s)
	if err := os.RemoveAll(c.State); err != nil {
		return err
	}
	c.println("Runner stopped; local session removed.")
	return nil
}

// closeMaster closes only this session's local Ansible master, if it still
// exists. A missing socket or an already-dead connection is harmless.
func (c *Client) closeMaster(s *Session) {
	home, err := os.UserHomeDir()
	if err == nil {
		socket := filepath.Join(home, ".runraft-cp", "runraft-"+s.ID)
		var info os.FileInfo
		if info, err = os.Stat(socket); err == nil && info.Mode()&os.ModeSocket != 0 {
			if err = RequirePrivate(filepath.Dir(socket), true); err == nil {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "ssh", "-F", c.path("ssh_config"), "-S", socket, "-O", "exit", "runraft")
				cmd.WaitDelay = time.Second
				_ = cmd.Run()
			}
		}
	}
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(c.Err, "Local SSH master cleanup could not be confirmed.")
	}
}
