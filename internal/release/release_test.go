package release

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

func TestNextVersion(t *testing.T) {
	tags := []string{"v0.9.9", "v0.10.2", "v1.0.0-rc.1", "nightly"}
	for _, c := range []struct {
		tags []string
		bump string
		want string
	}{
		{nil, "minor", "v0.1.0"}, {nil, "patch", "v0.0.1"}, {nil, "major", "v1.0.0"},
		{tags, "patch", "v0.10.3"}, {tags, "minor", "v0.11.0"}, {tags, "major", "v1.0.0"},
	} {
		got, err := NextVersion(c.tags, c.bump)
		if err != nil || got != c.want {
			t.Errorf("%v %s = %q, %v; want %q", c.tags, c.bump, got, err, c.want)
		}
	}
	if _, err := NextVersion(tags, "invalid"); err == nil {
		t.Error("invalid bump accepted")
	}
}

func gateRunner(rows []gateRun, calls *int) Runner {
	return func(name string, args ...string) (string, error) {
		*calls++
		b, _ := json.Marshal(rows)
		return string(b), nil
	}
}

func TestCheckGates(t *testing.T) {
	sha := strings.Repeat("a", 40)
	ok := gateRun{HeadSha: sha, Status: "completed", Conclusion: "success", URL: "u", DisplayTitle: "Endurance 15 minutes"}
	calls := 0
	r := &Release{Run: gateRunner([]gateRun{ok}, &calls), Out: io.Discard, Sleep: func(time.Duration) {}}
	if err := r.CheckGates("e/e", "main", sha); err != nil || calls != 3 {
		t.Fatalf("green: err=%v calls=%d", err, calls)
	}
	short, stale, running, failed := ok, ok, ok, ok
	short.DisplayTitle = "Endurance 1 minutes"
	stale.HeadSha = strings.Repeat("b", 40)
	running.Status = "in_progress"
	failed.Conclusion = "failure"
	for name, rows := range map[string][]gateRun{"missing": nil, "short": {short}, "stale": {stale}, "running": {running}, "failed": {failed}} {
		r := &Release{Run: gateRunner(rows, new(int)), Out: io.Discard, Sleep: func(time.Duration) {}}
		if err := r.CheckGates("e/e", "main", sha); err == nil {
			t.Errorf("%s: gate passed", name)
		}
	}
}

func TestDirtyCheckoutCannotPublish(t *testing.T) {
	var ran []string
	r := &Release{Out: io.Discard, Sleep: func(time.Duration) {}, Run: func(name string, args ...string) (string, error) {
		ran = append(ran, name)
		return " M README.md", nil
	}}
	if err := r.Publish("minor"); err == nil {
		t.Fatal("dirty checkout published")
	}
	for _, n := range ran {
		if n == "gh" {
			t.Fatal("gh called")
		}
	}
	if err := r.Publish("bad"); err == nil || len(ran) != 1 {
		t.Fatalf("invalid bump must fail before any command: %v %v", err, ran)
	}
}
