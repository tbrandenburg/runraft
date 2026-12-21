package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fixture struct {
	t          *testing.T
	tmp        string
	controller string
}

func newFixture(t *testing.T) *fixture {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(tmp, ".gitconfig"))
	f := &fixture{t: t, tmp: tmp, controller: filepath.Join(tmp, "controller")}
	f.checkout(f.controller)
	return f
}

func (f *fixture) checkout(path string) string {
	f.t.Helper()
	if err := os.MkdirAll(path, 0700); err != nil {
		f.t.Fatal(err)
	}
	mustGit(f.t, path, "init", "-q")
	mustGit(f.t, path, "remote", "add", "origin", "https://github.com/example/demo.git")
	return path
}

func (f *fixture) entries() []string {
	f.t.Helper()
	list, err := trustedRoots(f.tmp)
	if err != nil {
		f.t.Fatal(err)
	}
	return list
}

func (f *fixture) trust(dir string) (string, error) {
	var out bytes.Buffer
	err := Trust(&out, dir, f.controller)
	return out.String(), err
}

func (f *fixture) untrust(dir string) (string, error) {
	var out bytes.Buffer
	err := Untrust(&out, dir)
	return out.String(), err
}

func TestTrustPathsAndRepeat(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"plain", "with space", "re.g[ex]*+(chars)$", "a/b/nested"} {
		root := f.checkout(filepath.Join(f.tmp, "projects", name))
		sub := filepath.Join(root, "deep", "dir")
		if err := os.MkdirAll(sub, 0700); err != nil {
			t.Fatal(err)
		}
		canonical, err := filepath.EvalSymlinks(root)
		if err != nil {
			t.Fatal(err)
		}
		out, err := f.trust(sub)
		if err != nil || !strings.Contains(out, canonical) {
			t.Fatalf("%s: trust from subdirectory: %v %q", name, err, out)
		}
		if _, err := f.trust(root); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(sub, f.controller); err != nil {
			t.Fatalf("%s: not trusted after grant: %v", name, err)
		}
	}
	if len(f.entries()) != 4 {
		t.Fatalf("repeat grants must deduplicate: %v", f.entries())
	}
}

func TestUntrustExactAndLegacyDuplicates(t *testing.T) {
	f := newFixture(t)
	keep := f.checkout(filepath.Join(f.tmp, "keep"))
	target := f.checkout(filepath.Join(f.tmp, "tar.et"))
	lookalike := f.checkout(filepath.Join(f.tmp, "tarXet"))
	for _, dir := range []string{target, keep, target, lookalike, target} {
		mustGit(t, f.tmp, "config", "--global", "--add", key, dir)
	}
	if _, err := f.trust(target); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(strings.Join(f.entries(), "\n")+"\n", target+"\n"); n != 1 {
		t.Fatalf("grant must collapse duplicates, found %d", n)
	}
	mustGit(t, f.tmp, "config", "--global", "--add", key, target)
	out, err := f.untrust(target)
	if err != nil || !strings.Contains(out, target) || !strings.Contains(out, "not erased") {
		t.Fatalf("untrust: %v %q", err, out)
	}
	if got := strings.Join(f.entries(), ","); got != keep+","+lookalike {
		t.Fatalf("other entries must be preserved, got %s", got)
	}
	if _, err := Open(target, f.controller); err == nil {
		t.Fatal("run still allowed after untrust")
	}
	out, err = f.untrust(target)
	if err != nil || !strings.Contains(out, "not trusted") {
		t.Fatalf("repeat untrust: %v %q", err, out)
	}
	if _, err := Open(keep, f.controller); err != nil {
		t.Fatalf("other checkout lost trust: %v", err)
	}
}

func TestChangedOriginRefusesGrantAllowsRevoke(t *testing.T) {
	f := newFixture(t)
	root := f.checkout(filepath.Join(f.tmp, "project"))
	if _, err := f.trust(root); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{"https://github.com/example/other", "https://example.com/x/y.git"} {
		mustGit(t, root, "remote", "set-url", "origin", url)
		if _, err := f.untrust(root); err != nil {
			t.Fatal(err)
		}
		if len(f.entries()) != 0 {
			t.Fatal("revoke after origin change failed")
		}
		_, err := f.trust(root)
		if err == nil || len(f.entries()) != 0 {
			t.Fatalf("grant must be refused for %s: %v", url, err)
		}
		mustGit(t, root, "remote", "set-url", "origin", "https://github.com/example/demo")
		if _, err := f.trust(root); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRepoLocalConfigCannotGrant(t *testing.T) {
	f := newFixture(t)
	root := f.checkout(filepath.Join(f.tmp, "project"))
	mustGit(t, root, "config", "--local", key, root)
	if _, err := Open(root, f.controller); err == nil || !strings.Contains(err.Error(), "runraft trust") {
		t.Fatalf("local config granted trust: %v", err)
	}
	if _, err := f.untrust(root); err != nil {
		t.Fatal(err)
	}
}

func TestErrorsAreDistinguished(t *testing.T) {
	f := newFixture(t)
	plain := filepath.Join(f.tmp, "plain")
	if err := os.Mkdir(plain, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := f.trust(plain); err == nil || !strings.Contains(err.Error(), "not an eligible Git checkout") {
		t.Fatalf("non-Git directory: %v", err)
	}
	root := f.checkout(filepath.Join(f.tmp, "project"))
	if err := os.WriteFile(filepath.Join(f.tmp, ".gitconfig"), []byte("[bad"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{Trust(&bytes.Buffer{}, root, f.controller), Untrust(&bytes.Buffer{}, root)} {
		if err == nil || !strings.Contains(err.Error(), "bad config") {
			t.Fatalf("corrupt config must surface Git's diagnostic: %v", err)
		}
	}
	if _, err := trustedRoots(root); err == nil || !strings.Contains(err.Error(), "user Git configuration") {
		t.Fatalf("corrupt config must be a config error, not an empty list: %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	for _, err := range []error{Trust(&bytes.Buffer{}, root, f.controller), Untrust(&bytes.Buffer{}, root)} {
		if err == nil || !strings.Contains(err.Error(), "install Git") || strings.Contains(err.Error(), "not an eligible") {
			t.Fatalf("missing git must be reported as such: %v", err)
		}
	}
}
