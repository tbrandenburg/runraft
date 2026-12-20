package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0700); err != nil {
		t.Fatal(err)
	}
}

func mustGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if _, err := git(dir, args...); err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
}

func TestWorkspace(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(tmp, ".gitconfig"))
	root := filepath.Join(tmp, "one", "my project")
	other := filepath.Join(tmp, "two", "my project")
	controller := filepath.Join(tmp, "controller")
	instance := filepath.Join(controller, "worker's state")
	worker := filepath.Join(tmp, "worker")
	for _, dir := range []string{root, other, controller, instance, worker} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{root, other, controller} {
		mustGit(t, dir, "init", "-q")
		mustGit(t, dir, "remote", "add", "origin", "https://github.com/example/demo.git")
	}
	mustGit(t, root, "remote", "set-url", "origin", "git@github.com:example/demo.git")

	// Execute the real rsync server locally in place of SSH.
	t.Setenv("WORKER", worker)
	t.Setenv("CONFIG", filepath.Join(instance, "ssh_config"))
	t.Setenv("PATH", tmp+":"+os.Getenv("PATH"))
	write(t, filepath.Join(tmp, "ssh"), `#!/bin/bash
set -eu
touch "$WORKER/contacted"
[[ "$1" == -F && "$2" == "$CONFIG" && "$3" == -o && "$4" == BatchMode=yes && "$5" == runraft ]]
shift 5
[[ "$1" == rsync && "$2" == --server ]]
cd "$WORKER"
exec "$@"
`)
	write(t, filepath.Join(instance, "ready"), "")
	session := filepath.Join(instance, "session.json")
	write(t, session, `{"repo":"example/demo"}`)
	mustGit(t, root, "config", "--local", "runraft.trustedRoot", root)
	if _, err := Open(root, controller); err == nil || !strings.Contains(err.Error(), "--global") {
		t.Fatalf("expected trust instructions, got %v", err)
	}
	if _, err := Open(worker, controller); err == nil {
		t.Fatal("accepted non-Git folder")
	}
	for _, dir := range []string{root, other} {
		mustGit(t, dir, "config", "--global", "--add", "runraft.trustedRoot", dir)
	}
	mustGit(t, other, "remote", "set-url", "origin", "https://github.com/example/other")
	if _, err := Open(other, controller); err == nil {
		t.Fatal("accepted unrelated origin")
	}
	mustGit(t, other, "remote", "set-url", "origin", "https://github.com/example/demo")
	src := filepath.Join(root, "sub dir", "source file")
	write(t, src, "original")
	write(t, filepath.Join(root, "private.txt"), "synthetic")
	mustGit(t, root, "add", ".")
	write(t, src, "edited")
	write(t, filepath.Join(root, ".gitignore"), "cache/\n")
	write(t, filepath.Join(root, ".runraftignore"), "private.txt\n")
	write(t, filepath.Join(root, "scratch"), "untracked")
	for _, name := range []string{".env.local", "sub dir/test.key", ".runraft/key", "cache/file", ".ssh/id_ed25519"} {
		write(t, filepath.Join(root, name), "synthetic")
	}
	if err := os.Symlink(session, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	w, err := Open(filepath.Dir(src), controller)
	if err != nil || w.Relative != "sub dir" {
		t.Fatalf("nested discovery: %v", err)
	}
	again, err := Open(root, controller)
	if err != nil || again.Remote != w.Remote {
		t.Fatal("unstable workspace")
	}
	write(t, session, `{"repo":"example/other"}`)
	if _, err := w.Sync(instance); err == nil {
		t.Fatal("accepted unrelated session")
	}
	if _, err := os.Stat(filepath.Join(worker, "contacted")); !os.IsNotExist(err) {
		t.Fatal("contacted worker before authorization")
	}
	write(t, session, `{"repo":"example/demo"}`)
	sync := func(ws *Workspace, want int) {
		t.Helper()
		n, err := ws.Sync(instance)
		if err != nil || n != want {
			t.Fatalf("transferred %d files, want %d: %v", n, want, err)
		}
	}
	check := func(path, want string) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("unexpected file at %s: %v", path, err)
		}
	}
	sync(w, 4)
	dest := filepath.Join(worker, w.Remote)
	check(filepath.Join(dest, "sub dir/source file"), "edited")
	check(filepath.Join(dest, "scratch"), "untracked")
	for _, name := range []string{".git", ".env.local", ".runraft", ".ssh", "sub dir/test.key", "cache", "private.txt", "link"} {
		if _, err := os.Lstat(filepath.Join(dest, name)); !os.IsNotExist(err) {
			t.Fatalf("excluded path arrived: %s", name)
		}
	}
	second, err := Open(other, controller)
	if err != nil || second.Remote == w.Remote {
		t.Fatal("workspace collision")
	}
	write(t, filepath.Join(other, "scratch"), "separate")
	sync(second, 1)
	write(t, filepath.Join(dest, "cache/built"), "keep")
	sync(w, 0)
	write(t, src, "second")
	if err := os.Remove(filepath.Join(root, "scratch")); err != nil {
		t.Fatal(err)
	}
	sync(w, 1)
	check(filepath.Join(dest, "sub dir/source file"), "second")
	check(filepath.Join(dest, "cache/built"), "keep")
	check(filepath.Join(worker, second.Remote, "scratch"), "separate")
	if _, err := os.Stat(filepath.Join(dest, "scratch")); !os.IsNotExist(err) {
		t.Fatal("deleted source remained")
	}
	if _, err := os.Stat(filepath.Join(root, "cache/built")); !os.IsNotExist(err) {
		t.Fatal("copied remote cache back")
	}
}
