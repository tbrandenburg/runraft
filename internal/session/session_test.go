package session

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMetadataAcceptsValidEndpoint(t *testing.T) {
	if err := endpoint(t, nil).Validate(testSession()); err != nil {
		t.Fatal(err)
	}
}

func TestRejectWrongEndpoint(t *testing.T) {
	cases := map[string]map[string]string{
		"session": {"session": `"wrong"`}, "run_id": {"run_id": `"456"`},
		"host": {"host": `"bad.example"`}, "user": {"user": `"root"`},
		"port zero": {"port": `0`}, "port string": {"port": `"123"`},
		"host key type":  {"host_key": `"ssh-rsa AAA"`},
		"host key lines": {"host_key": `"ssh-ed25519 AAA\nextra"`},
		"short host":     {"host": `"` + strings.Repeat("a", 63) + `"`},
		"host suffix":    {"host": `"` + strings.Repeat("a", 64) + ` extra"`},
		"bore transport": {"transport": `"bore"`},
		"replayed":       {"attempt": `2`},
	}
	for name, mods := range cases {
		t.Run(name, func(t *testing.T) {
			if err := endpoint(t, mods).Validate(testSession()); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestGenerateConfiguration(t *testing.T) {
	f := newFixture(t)
	if err := f.c.configure(endpoint(t, nil), testSession()); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		data, err := os.ReadFile(f.c.path(name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	config := read("ssh_config")
	for _, want := range []string{"StrictHostKeyChecking yes", "HostKeyAlias runraft-" + sid, "Port 22",
		"HostName " + strings.Repeat("b", 64), "ProxyCommand " + f.c.State + "/iroh-ssh proxy %h"} {
		if !strings.Contains(config, want) {
			t.Errorf("ssh_config lacks %q:\n%s", want, config)
		}
	}
	if !strings.Contains(read("known_hosts"), "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample") {
		t.Error("known_hosts lacks host key")
	}
	var inv Inventory
	if err := json.Unmarshal([]byte(read("inventory.json")), &inv); err != nil {
		t.Fatal(err)
	}
	host := inv.All.Hosts["runraft"]
	home, _ := os.UserHomeDir()
	if !host.Become || host.Host != "runraft" || host.SSHTimeout != 45 ||
		!strings.Contains(host.SSHArgs, "ControlMaster=auto") ||
		!strings.Contains(host.ControlPath, sid) || host.ControlDir != filepath.Join(home, ".runraft-cp") {
		t.Errorf("unexpected inventory host: %+v", host)
	}
}

func TestPrivateStateAudit(t *testing.T) {
	f := newFixture(t)
	key := f.c.path("id_ed25519")
	mustAudit := func(wantErr bool) {
		t.Helper()
		if err := f.c.AuditState(); (err != nil) != wantErr {
			t.Fatalf("AuditState error = %v, want error %v", err, wantErr)
		}
	}
	mustAudit(false)
	if err := os.WriteFile(key, []byte("test-only"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustAudit(false)
	os.Chmod(key, 0o644)
	mustAudit(true)
	os.Remove(key)
	if err := os.Symlink("/dev/null", key); err != nil {
		t.Fatal(err)
	}
	mustAudit(true)
	os.Remove(key)
	os.Chmod(f.c.State, 0o755)
	mustAudit(true)
	os.RemoveAll(f.c.State)
	mustAudit(false)
}

func TestPrivateControlDirectory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path, err := ControlDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o700 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
	os.Chmod(path, 0o755)
	if _, err := ControlDirectory(); err == nil {
		t.Fatal("expected unsafe directory rejection")
	}
}

func TestEmptyStatusAndDownAreSafe(t *testing.T) {
	f := newFixture(t)
	os.RemoveAll(f.c.State)
	if err := f.c.Status(); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Down(); err != nil {
		t.Fatal(err)
	}
	if got := f.out.String(); !strings.Contains(got, "Stopped") || !strings.Contains(got, "Already stopped.") {
		t.Fatalf("output = %q", got)
	}
}

func TestPinnedEndpointCannotChange(t *testing.T) {
	f := newFixture(t)
	s := testSession()
	for range 2 {
		if err := f.c.pinEndpoint(endpoint(t, nil), s); err != nil {
			t.Fatal(err)
		}
	}
	for name, mods := range map[string]map[string]string{
		"host":     {"host": `"` + strings.Repeat("c", 64) + `"`},
		"host key": {"host_key": `"ssh-ed25519 AAA"`}} {
		if err := f.c.pinEndpoint(endpoint(t, mods), s); err == nil {
			t.Errorf("changed %s was accepted", name)
		}
	}
}

func TestReadRetryIsBounded(t *testing.T) {
	f := newFixture(t)
	calls := 0
	f.c.Run = func(time.Duration, string, ...string) (string, error) {
		calls++
		if calls == 1 {
			return "", &CommandError{Cmd: "gh", Code: 1}
		}
		return "ok\n", nil
	}
	if out, err := f.c.ghRead("api", "test"); err != nil || out != "ok" || calls != 2 {
		t.Fatalf("out=%q err=%v calls=%d", out, err, calls)
	}
	calls = 0
	f.c.Run = func(time.Duration, string, ...string) (string, error) {
		calls++
		return "", &CommandError{Cmd: "gh", Code: 1}
	}
	if _, err := f.c.ghRead("api", "test"); err == nil || calls != 3 {
		t.Fatalf("err=%v calls=%d, want failure after 3 calls", err, calls)
	}
}

func TestProbeIsolatesInheritedStdin(t *testing.T) {
	f := newFixture(t)
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	defer reader.Close()
	original := os.Stdin
	os.Stdin = reader
	defer func() { os.Stdin = original }()
	fakeBinaries(t, map[string]string{"ssh": `case " $* " in *" -n "*) ;; *) exit 2;; esac
cat >/dev/null`})
	f.c.ProbeTimeout = 3 * time.Second
	if !f.c.ProbeSSH() {
		t.Fatal("probe should succeed when stdin is /dev/null and -n is passed")
	}
}

func TestProbeFailureAndTimeoutAreRetryable(t *testing.T) {
	f := newFixture(t)
	fakeBinaries(t, map[string]string{"ssh": "exit 255"})
	if f.c.ProbeSSH() {
		t.Fatal("failing ssh must report not ready")
	}
	fakeBinaries(t, map[string]string{"ssh": "exec sleep 10"})
	f.c.ProbeTimeout = 200 * time.Millisecond
	start := time.Now()
	if f.c.ProbeSSH() || time.Since(start) > 5*time.Second {
		t.Fatal("timed-out probe must return false promptly")
	}
	if !strings.Contains(f.err.String(), "SSH probe timed out") {
		t.Fatalf("stderr = %q", f.err.String())
	}
}

func TestIrohSupportedPlatforms(t *testing.T) {
	for _, c := range [][3]string{{"Linux", "x86_64", "iroh-ssh.linux"},
		{"Linux", "aarch64", "iroh-ssh.linux-aarch64"}, {"Darwin", "arm64", "iroh-ssh.macos"}} {
		if asset, _, err := IrohAsset(c[0], c[1]); err != nil || asset != c[2] {
			t.Errorf("%s/%s = %q, %v", c[0], c[1], asset, err)
		}
	}
	if _, _, err := IrohAsset("Darwin", "x86_64"); err == nil {
		t.Fatal("expected unsupported platform error")
	}
}

func TestIrohDownloadChecksum(t *testing.T) {
	f := newFixture(t)
	payload := "example-binary"
	body := &payload
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte(*body))
	}))
	defer srv.Close()
	f.c.IrohBase = srv.URL
	sum := sha256.Sum256([]byte(payload))
	digest := hex.EncodeToString(sum[:])
	f.c.Asset = func() (string, string, error) { return "example", digest, nil }
	dest := filepath.Join(t.TempDir(), "iroh-ssh")
	if err := f.c.InstallIroh(dest); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(dest); string(data) != payload {
		t.Fatalf("content = %q", data)
	}
	if info, _ := os.Stat(dest); info.Mode().Perm() != 0o700 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
	bad := "bad"
	body = &bad
	if err := f.c.InstallIroh(dest); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("err = %v", err)
	}
	if data, _ := os.ReadFile(dest); string(data) != payload {
		t.Fatal("verified binary was replaced by a bad download")
	}
	if _, err := os.Stat(dest + ".download"); err == nil {
		t.Fatal("temporary download left behind")
	}
	if hits.Load() != 2 {
		t.Fatalf("integrity errors must not be retried; hits=%d", hits.Load())
	}
}

func TestIrohDownloadRetriesOnlyTransientErrors(t *testing.T) {
	for status, want := range map[int]int32{http.StatusServiceUnavailable: 3, http.StatusNotFound: 1} {
		f := newFixture(t)
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(status)
		}))
		f.c.IrohBase = srv.URL
		f.c.Asset = func() (string, string, error) { return "example", "0", nil }
		if err := f.c.InstallIroh(filepath.Join(t.TempDir(), "iroh-ssh")); err == nil {
			t.Fatalf("status %d: expected error", status)
		}
		srv.Close()
		if hits.Load() != want {
			t.Errorf("status %d: hits = %d, want %d", status, hits.Load(), want)
		}
	}
}

func TestOriginHTTPSAndSSH(t *testing.T) {
	f := newFixture(t)
	for _, origin := range []string{"https://github.com/owner/fork.git", "git@github.com:owner/fork.git"} {
		f.c.Run = func(time.Duration, string, ...string) (string, error) { return origin + "\n", nil }
		if repo, err := f.c.repoName(); err != nil || repo != "owner/fork" {
			t.Errorf("%s -> %q, %v", origin, repo, err)
		}
	}
	f.c.Run = func(time.Duration, string, ...string) (string, error) { return "https://example.com/a/b", nil }
	if _, err := f.c.repoName(); err == nil {
		t.Error("non-GitHub origin must be rejected")
	}
}

func TestFindOnlyMatchingRun(t *testing.T) {
	f := newFixture(t)
	f.c.Run = func(time.Duration, string, ...string) (string, error) {
		return `[{"databaseId":1,"displayTitle":"unrelated"},{"databaseId":2,"displayTitle":"RunRaft ` + sid + `"}]`, nil
	}
	s := &Session{ID: sid, Repo: "owner/fork"}
	if id, err := f.c.findRun(s); err != nil || id != 2 || s.RunID != 2 {
		t.Fatalf("id=%d err=%v run_id=%d", id, err, s.RunID)
	}
	if saved, err := f.c.readSession(); err != nil || saved.RunID != 2 {
		t.Fatalf("saved=%+v err=%v", saved, err)
	}
}
