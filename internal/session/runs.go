package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"time"
)

type runInfo struct {
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"html_url"`
	Attempt    int    `json:"run_attempt"`
}

func (c *Client) findRun(s *Session) (int64, error) {
	if s.RunID != 0 {
		return s.RunID, nil
	}
	out, err := c.ghRead("run", "list", "-R", s.Repo, "--workflow", workflow,
		"--event", "workflow_dispatch", "--limit", "100", "--json", "databaseId,displayTitle")
	if err != nil {
		return 0, err
	}
	var runs []struct {
		ID    int64  `json:"databaseId"`
		Title string `json:"displayTitle"`
	}
	if err := json.Unmarshal([]byte(out), &runs); err != nil {
		return 0, err
	}
	var matches []int64
	for _, r := range runs {
		if r.Title == "RunRaft "+s.ID {
			matches = append(matches, r.ID)
		}
	}
	if len(matches) > 1 {
		return 0, errors.New("Multiple matching runs; cancel manually in GitHub Actions.")
	}
	if len(matches) == 0 {
		return 0, nil
	}
	s.RunID = matches[0]
	return matches[0], c.saveSession(s)
}

func (c *Client) view(s *Session) (runInfo, error) {
	info := runInfo{Attempt: 1}
	out, err := c.ghRead("api", "repos/"+s.Repo+"/actions/runs/"+strconv.FormatInt(s.RunID, 10))
	if err != nil {
		return info, err
	}
	return info, json.Unmarshal([]byte(out), &info)
}

// ProbeSSH is a side-effect-free readiness check; only it is retried, not
// user commands. A nil stdin/stdout keeps inherited descriptors away from
// SSH's nonblocking channel loop.
func (c *Client) ProbeSSH() bool {
	ctx, cancel := context.WithTimeout(context.Background(), c.ProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ssh", "-n", "-F", c.path("ssh_config"), "runraft", "true")
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		fmt.Fprintln(c.Err, "SSH probe timed out")
		return false
	}
	return err == nil
}
