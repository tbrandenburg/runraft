package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed skills/runraft/SKILL.md
var skillText string

const skillUsage = "runraft skill [install|uninstall [codex|claude|opencode]]"

func skill(args []string) error {
	if len(args) == 0 {
		_, err := fmt.Print(skillText)
		return err
	}
	if args[0] == "--help" {
		fmt.Println(skillUsage)
		fmt.Println("Print SKILL.md, or manage a user copy. Default: ~/.agents/skills (Codex and OpenCode).")
		return nil
	}
	if len(args) > 2 || (args[0] != "install" && args[0] != "uninstall") {
		return errors.New(skillUsage)
	}
	agent := "codex"
	if len(args) == 2 {
		agent = args[1]
	}
	base := map[string]string{
		"codex":    ".agents/skills",
		"claude":   ".claude/skills",
		"opencode": ".config/opencode/skills",
	}[agent]
	if base == "" {
		return errors.New(skillUsage)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer root.Close()
	dir := filepath.Join(base, "runraft")
	path := filepath.Join(dir, "SKILL.md")
	install := args[0] == "install"
	if install {
		if err := root.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	info, err := root.Lstat(dir)
	if err == nil && !info.IsDir() {
		return fmt.Errorf("refusing non-directory or symlink: %s", dir)
	}
	info, err = root.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if !install {
			return nil
		}
		f, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = f.WriteString(skillText)
		closeErr := f.Close()
		if err := errors.Join(err, closeErr); err != nil {
			_ = root.Remove(path)
			return err
		}
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return fmt.Errorf("refusing non-file or symlink: %s", path)
	default:
		data, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		if string(data) != skillText {
			return fmt.Errorf("preserving different %s; compare with runraft skill and reconcile manually", path)
		}
		if !install {
			if err := root.Remove(path); err != nil {
				return err
			}
			_ = root.Remove(dir) // Only succeeds when empty.
		}
	}
	fmt.Printf("%s: %s\n", args[0], filepath.Join(home, path))
	return nil
}
