package session

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// RequirePrivate refuses symlinks, foreign owners and group/world-accessible state.
func RequirePrivate(path string, directory bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	kind := info.Mode().IsRegular()
	if directory {
		kind = info.IsDir()
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !kind || !ok || int(stat.Uid) != os.Getuid() || info.Mode().Perm()&0o077 != 0 {
		return errors.New("Unsafe local permissions or file type: " + path +
			". Session files must be owned by you and private.")
	}
	return nil
}

// AuditState verifies the state directory and its direct entries.
func (c *Client) AuditState() error {
	if err := RequirePrivate(c.State, true); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	entries, err := os.ReadDir(c.State)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(c.State, entry.Name())
		if err := RequirePrivate(path, IsDir(path)); err != nil {
			return err
		}
	}
	return nil
}

// ControlDirectory returns ~/.runraft-cp. Sockets live outside long checkout
// paths; existing unsafe directories are rejected, not modified.
func ControlDirectory() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(home, ".runraft-cp")
	if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	return path, RequirePrivate(path, true)
}
