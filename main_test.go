package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMissingPrerequisites(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "runraft")
	if err := os.WriteFile(binary, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := launch(binary, nil); err == nil || !strings.Contains(err.Error(), "task install") {
		t.Fatalf("expected checkout recovery instructions, got %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "scripts"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "scripts", "instances.py"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	if err := launch(binary, nil); err == nil || !strings.Contains(err.Error(), "python3") {
		t.Fatalf("expected Python instructions, got %v", err)
	}
}
