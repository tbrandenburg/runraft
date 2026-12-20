package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func excluded(name string) bool {
	for _, part := range strings.Split(strings.ToLower(name), "/") {
		switch part {
		case ".git", ".runraft", ".runraft-cli", ".ssh", ".env", ".aws", ".gnupg", ".netrc", ".npmrc":
			return true
		}
		if strings.HasPrefix(part, ".env.") || strings.HasSuffix(part, ".key") ||
			strings.HasSuffix(part, ".pem") || strings.HasPrefix(part, "id_rsa") ||
			strings.HasPrefix(part, "id_ed25519") || strings.HasPrefix(part, "id_ecdsa") {
			return true
		}
	}
	return false
}

// Never follow a symlink, including a tracked directory replaced by a link.
func regular(root, name string) (bool, error) {
	if !filepath.IsLocal(name) || filepath.Clean(name) != name || name == "." {
		return false, nil
	}
	var info os.FileInfo
	for _, part := range strings.Split(name, "/") {
		root = filepath.Join(root, part)
		var err error
		info, err = os.Lstat(root)
		if err != nil {
			return false, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return false, nil
		}
	}
	return info.Mode().IsRegular(), nil
}

func (w *Workspace) files() ([]string, error) {
	ignored := map[string]bool{}
	ok, err := regular(w.root, ".runraftignore")
	if err == nil {
		if !ok {
			return nil, errors.New(".runraftignore must be a regular file")
		}
		names, err := git(w.root, "ls-files", "-z", "-coi", "--exclude-from=.runraftignore")
		if err != nil {
			return nil, fmt.Errorf("read .runraftignore: %w", err)
		}
		for _, name := range strings.Split(names, "\x00") {
			ignored[name] = true
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	names, err := git(w.root, "ls-files", "-z", "-co", "--exclude-standard")
	if err != nil {
		return nil, fmt.Errorf("list project files: %w", err)
	}
	var files []string
	for _, name := range strings.Split(names, "\x00") {
		if name == "" || ignored[name] || excluded(name) {
			continue
		}
		ok, err := regular(w.root, name)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if ok {
			files = append(files, name)
		}
	}
	return files, nil
}

// Sync requires the controller's ready instance directory. The caller serializes
// operations for the same workspace and instance.
func (w *Workspace) Sync(instance string) (int, error) {
	var session struct{ Repo string }
	data, err := os.ReadFile(filepath.Join(instance, "session.json"))
	if err != nil || json.Unmarshal(data, &session) != nil || !strings.EqualFold(session.Repo, w.repo) {
		return 0, errors.New("runner session must belong to the workspace repository")
	}
	if _, err := os.Stat(filepath.Join(instance, "ready")); err != nil {
		return 0, errors.New("runner is not ready")
	}
	config := filepath.Join(instance, "ssh_config")
	// rsync parses -e itself. Double embedded quotes inside a quoted argument.
	shell := "ssh -F '" + strings.ReplaceAll(config, "'", "''") + "' -o BatchMode=yes"
	return w.transfer(instance, shell, "runraft:"+w.Remote+"/")
}

func (w *Workspace) transfer(instance, shell, destination string) (int, error) {
	files, err := w.files()
	if err != nil {
		return 0, err
	}
	// Only propagate deletions of previously synced source files. A blanket
	// --delete would also remove dependency caches created on the worker.
	manifest := filepath.Join(instance, filepath.Base(w.Remote)+".files")
	prev, err := os.ReadFile(manifest)
	if err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	var input bytes.Buffer
	for _, name := range files {
		input.WriteString(name + "\x00")
	}
	for _, name := range strings.Split(string(prev), "\x00") {
		if _, err := regular(w.root, name); os.IsNotExist(err) {
			input.WriteString(name + "\x00")
		}
	}
	cmd := exec.Command("rsync", "-ptc", "--mkpath", "--from0", "--files-from=-",
		"--delete-missing-args", "--out-format=%i", "-e", shell, "--", "./", destination)
	cmd.Dir, cmd.Stdin, cmd.Stderr = w.root, &input, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("workspace rsync: %w", err)
	}
	count := 0
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "<f") || strings.HasPrefix(line, ">f") {
			count++
		}
	}
	return count, os.WriteFile(manifest, []byte(strings.Join(files, "\x00")), 0600)
}
