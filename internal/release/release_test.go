package release

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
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

// publishRunner fakes a releasable repo and logs every command line.
func publishRunner(t *testing.T, log *[]string, buildErr error, content string) Runner {
	sha := strings.Repeat("a", 40)
	green, _ := json.Marshal([]gateRun{{HeadSha: sha, Status: "completed", Conclusion: "success", URL: "u", DisplayTitle: "Endurance 15 minutes"}})
	return func(name string, args ...string) (string, error) {
		line := name + " " + strings.Join(args, " ")
		*log = append(*log, line)
		switch {
		case line == "git status --porcelain", strings.HasPrefix(line, "git ls-remote"), strings.Contains(line, "/tags --jq"):
			return "", nil
		case strings.HasPrefix(line, "git remote get-url"):
			return "https://github.com/e/e", nil
		case line == "gh api repos/e/e":
			return `{"default_branch":"main"}`, nil
		case line == "git branch --show-current":
			return "main", nil
		case line == "git rev-parse HEAD", strings.Contains(line, "/commits/main"):
			return sha, nil
		case strings.HasPrefix(line, "gh run list"):
			return string(green), nil
		case strings.HasPrefix(line, "gh release create"):
			// Temp dir is removed after Publish, so capture asset contents now.
			for _, a := range args[len(args)-2:] {
				b, err := os.ReadFile(a)
				if err != nil {
					t.Fatal(err)
				}
				*log = append(*log, "asset "+filepath.Base(a)+"="+string(b))
			}
		case name == "env":
			if buildErr != nil {
				return "", buildErr
			}
			for i, a := range args {
				if a == "-o" {
					if err := os.WriteFile(args[i+1], []byte(content), 0o755); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		return "https://example/release", nil
	}
}

func indexOf(log []string, prefix string) int {
	for i, l := range log {
		if strings.HasPrefix(l, prefix) {
			return i
		}
	}
	return -1
}

func TestPublishAttachesBuiltBinaryAndChecksum(t *testing.T) {
	var log []string
	r := &Release{Out: io.Discard, Sleep: func(time.Duration) {}, Run: publishRunner(t, &log, nil, "fake-binary-bytes")}
	if err := r.Publish("minor"); err != nil {
		t.Fatal(err)
	}
	build, push, create := indexOf(log, "env "), indexOf(log, "git push origin"), indexOf(log, "gh release create")
	if build < 0 || push < 0 || create < 0 || !(build < push && push < create) {
		t.Fatalf("want build < push < create, got %d %d %d in %v", build, push, create, log)
	}
	if !strings.Contains(log[build], "GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath") {
		t.Errorf("build flags wrong: %s", log[build])
	}
	fields := strings.Fields(log[create])
	bin, sum := fields[len(fields)-2], fields[len(fields)-1]
	if filepath.Base(bin) != "runraft_linux_amd64" || filepath.Base(sum) != "runraft_linux_amd64.sha256" {
		t.Fatalf("asset args wrong: %s %s", bin, sum)
	}
	for _, flag := range []string{"--verify-tag", "--generate-notes", "--title"} {
		if !strings.Contains(log[create], flag) {
			t.Errorf("missing %s", flag)
		}
	}
	// Expected digest from `printf fake-binary-bytes | sha256sum`.
	wantSum := "asset runraft_linux_amd64.sha256=eda8235afb942da601162aacf841ef43e0076abc45ff8939dd1039ce39df7e68  runraft_linux_amd64\n"
	if indexOf(log, wantSum) < 0 {
		t.Errorf("checksum file not in sha256sum format for built bytes: %q", log)
	}
	if indexOf(log, "asset runraft_linux_amd64=fake-binary-bytes") < 0 {
		t.Errorf("binary asset content wrong: %q", log)
	}
}

func TestBuildFailureCreatesNoTagOrRelease(t *testing.T) {
	var log []string
	r := &Release{Out: io.Discard, Sleep: func(time.Duration) {}, Run: publishRunner(t, &log, errors.New("compile error"), "")}
	err := r.Publish("minor")
	if err == nil || !strings.Contains(err.Error(), "compile error") {
		t.Fatalf("want build error, got %v", err)
	}
	if indexOf(log, "env ") < 0 {
		t.Fatal("build never ran")
	}
	if indexOf(log, "git push") >= 0 || indexOf(log, "gh release create") >= 0 {
		t.Fatalf("tag or release attempted after build failure: %v", log)
	}
}
