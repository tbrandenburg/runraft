package instances

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

type call struct {
	name, command string
	args          []string
}

type fixture struct {
	m     *Manager
	out   *bytes.Buffer
	err   *bytes.Buffer
	mu    sync.Mutex
	calls []call
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	f := &fixture{out: &bytes.Buffer{}, err: &bytes.Buffer{}}
	f.m = New(t.TempDir())
	f.m.Out, f.m.Err = f.out, f.err
	f.m.Verify = func(bool) error { return nil }
	f.m.Worker = func(name, command string, args []string, _, _ io.Writer) int {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, call{name, command, args})
		return 0
	}
	return f
}

func (f *fixture) instance(t *testing.T, name string, ready bool) string {
	t.Helper()
	dir := f.m.instanceDir(name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if !ready {
		return dir
	}
	if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	body := `{"all":{"hosts":{"` + name + `":{"ansible_host":"runraft"}}}}`
	if err := os.WriteFile(filepath.Join(dir, "inventory.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestNamesAndCount(t *testing.T) {
	cases := []struct {
		name  string
		count int
		want  []string
	}{
		{"", 1, []string{"runraft"}}, {"db", 1, []string{"db"}},
		{"", 3, []string{"node-1", "node-2", "node-3"}}, {"worker", 2, []string{"worker-1", "worker-2"}},
	}
	for _, c := range cases {
		got, err := RequestedNames(c.name, c.count)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q x%d = %v, %v; want %v", c.name, c.count, got, err, c.want)
		}
	}
	for _, name := range []string{"../escape", "-flag", "all", "localhost", "ungrouped", "A", strings.Repeat("a", 33), "a b"} {
		if _, err := RequestedNames(name, 1); err == nil {
			t.Errorf("%q accepted", name)
		}
	}
	for _, count := range []int{0, 6} {
		if _, err := RequestedNames("", count); err == nil {
			t.Errorf("count %d accepted", count)
		}
	}
}

func TestCombinedAndSelectedInventory(t *testing.T) {
	f := newFixture(t)
	f.instance(t, "web", true)
	f.instance(t, "db", true)
	f.instance(t, "pending", false)
	path, err := f.m.inventory([]string{"db", "pending", "web"}, false)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var inv struct {
		All struct{ Hosts map[string]json.RawMessage }
	}
	if err := json.Unmarshal(data, &inv); err != nil || len(inv.All.Hosts) != 2 || inv.All.Hosts["web"] == nil || inv.All.Hosts["db"] == nil {
		t.Fatalf("combined hosts = %s, %v", data, err)
	}
	if got, err := f.m.inventory([]string{"db"}, true); err != nil || got != filepath.Join(f.m.instanceDir("db"), "inventory.json") {
		t.Fatalf("selected = %q, %v", got, err)
	}
	if _, err := f.m.inventory([]string{"pending"}, true); err == nil {
		t.Fatal("pending instance accepted")
	}
}

func TestDownRequiresExplicitAll(t *testing.T) {
	f := newFixture(t)
	f.instance(t, "web", false)
	f.instance(t, "db", false)
	if err := f.m.Run([]string{"down"}); err != nil || len(f.calls) != 0 {
		t.Fatalf("bare down: %v %v", err, f.calls)
	}
	if err := f.m.Run([]string{"--name", "db", "down"}); err != nil || !reflect.DeepEqual(f.calls, []call{{"db", "down", nil}}) {
		t.Fatalf("named down: %v %v", err, f.calls)
	}
	f.calls = nil
	if err := f.m.Run([]string{"--all", "true", "down"}); err != nil {
		t.Fatal(err)
	}
	got := []string{f.calls[0].name, f.calls[1].name}
	slices.Sort(got)
	if len(f.calls) != 2 || !slices.Equal(got, []string{"db", "web"}) {
		t.Fatalf("all down: %v", f.calls)
	}
	f.calls = nil
	if err := f.m.Run([]string{"--name", "db", "--all", "true", "down"}); err == nil || len(f.calls) != 0 {
		t.Fatalf("name with --all: %v", err)
	}
}

func TestCapacityIncludesExistingState(t *testing.T) {
	f := newFixture(t)
	for _, n := range []string{"node-1", "node-2", "node-3", "node-4", "node-5"} {
		f.instance(t, n, false)
	}
	if err := f.m.Run([]string{"--name", "extra", "up"}); err == nil || len(f.calls) != 0 {
		t.Fatalf("extra accepted: %v %v", err, f.calls)
	}
	if err := f.m.Run([]string{"--count", "5", "up"}); err != nil || len(f.calls) != 5 {
		t.Fatalf("five accepted: %v %v", err, f.calls)
	}
	if got := f.calls[0]; got.command != "up" || !slices.Equal(got.args, []string{"60"}) {
		t.Fatalf("worker call = %v", got)
	}
}

func TestPartialBatchKeepsOtherResults(t *testing.T) {
	f := newFixture(t)
	f.m.Worker = func(name, _ string, _ []string, out, _ io.Writer) int {
		out.Write([]byte("output of " + name + "\n"))
		if name == "bad" {
			return 1
		}
		return 0
	}
	if code := f.m.batch([]string{"ok", "bad"}, "up", "60"); code != 1 {
		t.Fatalf("code = %d", code)
	}
	if want := "up: ok, bad\n[ok] OK\noutput of ok\n[bad] FAILED\noutput of bad\n"; f.out.String() != want {
		t.Fatalf("out = %q", f.out.String())
	}
	if !strings.Contains(f.err.String(), "Failed: bad. Successful instances") {
		t.Fatalf("err = %q", f.err.String())
	}
}

func TestLegacyAndSymlinkStateRejected(t *testing.T) {
	f := newFixture(t)
	base := f.m.base()
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "session.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.m.Run([]string{"status"}); err == nil || !strings.Contains(err.Error(), "Legacy") {
		t.Fatalf("legacy file: %v", err)
	}
	os.Remove(filepath.Join(base, "session.json"))
	if err := os.Symlink(base, filepath.Join(base, "instances")); err != nil {
		t.Fatal(err)
	}
	if err := f.m.Run([]string{"status"}); err == nil || !strings.Contains(err.Error(), "Unsafe") {
		t.Fatalf("symlink: %v", err)
	}
}

func TestWorkerArgumentsPassWithoutShell(t *testing.T) {
	f := newFixture(t)
	var got []string
	f.m.Exec = func(path string, argv, _ []string) error {
		got = argv
		return errors.New("stop")
	}
	f.instance(t, "web", true)
	if err := os.WriteFile(filepath.Join(f.m.instanceDir("web"), "ssh_config"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ssh := t.TempDir()
	os.WriteFile(filepath.Join(ssh, "ssh"), []byte("#!/bin/sh\n"), 0o700)
	t.Setenv("PATH", ssh)
	if err := f.m.Run([]string{"--name", "web", "exec", "printf", "%s", "$(not-a-command)"}); err == nil || err.Error() != "stop" {
		t.Fatalf("err = %v", err)
	}
	want := []string{"ssh", "-F", filepath.Join(f.m.instanceDir("web"), "ssh_config"), "runraft", "printf %s '$(not-a-command)'"}
	if !slices.Equal(got, want) {
		t.Fatalf("argv = %q", got)
	}
}

func TestEmptyStatusDoesNotCreateState(t *testing.T) {
	f := newFixture(t)
	if err := f.m.Run([]string{"status"}); err != nil || f.out.String() != "No managed instances.\n" {
		t.Fatalf("status: %v %q", err, f.out.String())
	}
	if _, err := os.Stat(f.m.base()); !os.IsNotExist(err) {
		t.Fatalf("state created: %v", err)
	}
}
