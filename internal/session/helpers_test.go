package session

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sid = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

type fixture struct {
	c        *Client
	out, err *bytes.Buffer
	sleeps   []time.Duration
}

// newFixture returns a client whose state lives in a private temp dir and
// whose HOME is isolated; Run fails the test unless a test replaces it.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	f := &fixture{out: &bytes.Buffer{}, err: &bytes.Buffer{}}
	f.c = New(root)
	f.c.State = filepath.Join(root, "state")
	if err := os.Mkdir(f.c.State, 0o700); err != nil {
		t.Fatal(err)
	}
	f.c.Out, f.c.Err = f.out, f.err
	f.c.Sleep = func(d time.Duration) { f.sleeps = append(f.sleeps, d) }
	f.c.Run = func(time.Duration, string, ...string) (string, error) {
		t.Fatal("unexpected command execution")
		return "", nil
	}
	return f
}

func testSession() *Session { return &Session{ID: sid, RunID: 123, Repo: "owner/fork"} }

func endpointJSON(t *testing.T, mods map[string]string) []byte {
	t.Helper()
	fields := map[string]string{
		"session": `"` + sid + `"`, "run_id": `"123"`, "host": `"` + strings.Repeat("b", 64) + `"`,
		"transport": `"iroh"`, "user": `"runner"`, "port": `22`,
		"host_key": `"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample"`}
	raw := map[string]json.RawMessage{}
	for k, v := range fields {
		raw[k] = json.RawMessage(v)
	}
	for k, v := range mods {
		raw[k] = json.RawMessage(v)
	}
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func endpoint(t *testing.T, mods map[string]string) Endpoint {
	t.Helper()
	e, err := ParseEndpoint(endpointJSON(t, mods))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func fakeBinaries(t *testing.T, scripts map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
