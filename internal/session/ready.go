package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

const replayed = "Replayed target workflow; start a new session."

func (c *Client) hasArtifact(s *Session, id int64) (bool, error) {
	out, err := c.ghRead("api", "repos/"+s.Repo+"/actions/runs/"+strconv.FormatInt(id, 10)+"/artifacts")
	if err != nil {
		return false, err
	}
	var list struct {
		Artifacts []struct {
			Name    string `json:"name"`
			Expired bool   `json:"expired"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		return false, err
	}
	for _, a := range list.Artifacts {
		if a.Name == "runraft-"+s.ID && !a.Expired {
			return true, nil
		}
	}
	return false, nil
}

// fetchEndpoint downloads into a fresh directory to avoid stale or partial
// files on resume. ok is false when storage is not yet readable.
func (c *Client) fetchEndpoint(s *Session, id int64) (e Endpoint, ok bool, err error) {
	dir, err := os.MkdirTemp(c.State, "")
	if err != nil {
		return e, false, err
	}
	defer os.RemoveAll(dir)
	if _, err := c.ghRead("run", "download", strconv.FormatInt(id, 10), "-R", s.Repo,
		"-n", "runraft-"+s.ID, "-D", dir); err != nil {
		if isCommandError(err) {
			return e, false, nil
		}
		return e, false, err
	}
	data, err := os.ReadFile(dir + "/endpoint.json")
	if err != nil {
		return e, false, err
	}
	e, err = ParseEndpoint(data)
	return e, err == nil, err
}

// WaitReady discovers the run, pins its endpoint and waits for SSH.
func (c *Client) WaitReady(s *Session) error {
	deadline := time.Now().Add(300 * time.Second)
	ready := c.path("ready")
	if err := os.Remove(ready); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	c.println("[" + c.Instance + "] Waiting for SSH access...")
	for time.Now().Before(deadline) {
		id, err := c.findRun(s)
		if err != nil {
			return err
		}
		if id == 0 {
			c.Sleep(4 * time.Second)
			continue
		}
		info, err := c.view(s)
		if err != nil {
			return err
		}
		if info.Attempt != 1 {
			return errors.New(replayed)
		}
		if info.Status == "completed" {
			return fmt.Errorf("Session ended (%s). Run task down, then task up. %s", info.Conclusion, info.URL)
		}
		found, err := c.hasArtifact(s, id)
		if err != nil {
			return err
		}
		if found {
			e, ok, err := c.fetchEndpoint(s, id)
			if err != nil {
				return err
			}
			if !ok {
				c.Sleep(4 * time.Second)
				continue
			}
			if err := c.pinEndpoint(e, s); err != nil {
				return err
			}
			if done, err := c.waitProbe(s, info.URL, deadline); done || err != nil {
				return err
			}
			break
		}
		c.Sleep(4 * time.Second)
	}
	return errors.New("Runner discovery/readiness timed out. Run task up to reconnect, or task down.")
}

func (c *Client) waitProbe(s *Session, url string, deadline time.Time) (bool, error) {
	for time.Now().Before(deadline) {
		if c.ProbeSSH() {
			file, err := os.OpenFile(c.path("ready"), os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				return false, err
			}
			file.Close()
			c.println("[" + c.Instance + "] Ready: " + url)
			c.println("Connect: task ssh NAME=" + c.Instance)
			c.println("Stop:    task down NAME=" + c.Instance)
			return true, nil
		}
		now, err := c.view(s)
		if err != nil {
			return false, err
		}
		if now.Status == "completed" {
			return false, errors.New("Target ended during SSH readiness check.")
		}
		c.Sleep(3 * time.Second)
	}
	return false, nil
}
