package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLifecycleCommandsNeedNoExternalInterpreter(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "runraft")
	if err := os.WriteFile(binary, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	if err := launch(binary, []string{"status"}); err != nil {
		t.Fatalf("status without state: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".runraft")); !os.IsNotExist(err) {
		t.Fatalf("status created state: %v", err)
	}
	if err := launch(binary, nil); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("expected usage, got %v", err)
	}
	if err := launch(binary, []string{"--name", "BAD", "status"}); err == nil || !strings.Contains(err.Error(), "NAME must be") {
		t.Fatalf("expected name validation, got %v", err)
	}
}

func TestRootOverrideSelectsStateDirectory(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "runraft")
	if err := os.WriteFile(binary, nil, 0600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Setenv("RUNRAFT_ROOT", root)
	skipTransportCheck = true
	t.Cleanup(func() { skipTransportCheck = false })
	if err := os.MkdirAll(filepath.Join(root, ".runraft", "instances", "x"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := launch(binary, []string{"--name", "x", "exec", "true"}); err == nil || !strings.Contains(err.Error(), "No ready SSH configuration") {
		t.Fatalf("expected the override root's instance to be used, got %v", err)
	}
}
