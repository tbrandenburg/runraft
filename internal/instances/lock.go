package instances

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"syscall"

	"github.com/tbrandenburg/runraft/internal/session"
)

const maxTransport = 32 * 1024 * 1024

var allowed = map[string]bool{"instances": true, "iroh-ssh": true, "inventory.json": true,
	"inventory.tmp": true, "iroh-ssh.download": true}

func (m *Manager) base() string { return filepath.Join(m.Root, ".runraft") }

func (m *Manager) instanceDir(name string) string {
	return filepath.Join(m.base(), "instances", name)
}

// withLock serializes lifecycle and inventory changes across local invocations.
// fn learns whether the state directory exists.
func (m *Manager) withLock(create bool, fn func(exists bool) error) error {
	if create {
		if err := os.Mkdir(m.base(), 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	if err := session.RequirePrivate(m.base(), true); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fn(false)
		}
		return err
	}
	fd, err := syscall.Open(m.base(), syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	if err := syscall.Flock(fd, syscall.LOCK_EX); err != nil {
		return err
	}
	if err := session.RequirePrivate(m.base(), true); err != nil {
		return err
	}
	entries, err := os.ReadDir(m.base())
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !allowed[entry.Name()] {
			return errors.New("Legacy or unexpected local state. Stop old sessions using the previous version before upgrading; do not delete live session state.")
		}
		if err := session.RequirePrivate(filepath.Join(m.base(), entry.Name()), entry.Name() == "instances"); err != nil {
			return err
		}
	}
	if create {
		if err := os.Mkdir(filepath.Join(m.base(), "instances"), 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return fn(true)
}

func (m *Manager) managedNames() ([]string, error) {
	dir := filepath.Join(m.base(), "instances")
	if _, err := os.Stat(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if err := session.RequirePrivate(dir, true); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if _, err := session.ValidateName(entry.Name()); err != nil {
			return nil, err
		}
		if err := session.RequirePrivate(filepath.Join(dir, entry.Name()), true); err != nil {
			return nil, err
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

func (m *Manager) verifyTransport(install bool) error {
	if m.Verify != nil {
		return m.Verify(install)
	}
	binary := filepath.Join(m.base(), "iroh-ssh")
	if _, err := os.Stat(binary); install && err != nil {
		if err := session.New(m.Root).InstallIroh(binary); err != nil {
			return err
		}
	}
	if err := session.RequirePrivate(binary, false); err != nil {
		return err
	}
	_, expected, err := session.HostAsset()
	if err != nil {
		return err
	}
	file, err := os.Open(binary)
	if err != nil {
		return err
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, io.LimitReader(file, maxTransport+1)); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != expected {
		return errors.New("Shared transport checksum mismatch. Stop sessions and investigate before reinstalling.")
	}
	return nil
}
