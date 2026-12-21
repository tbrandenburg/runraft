package instances

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/tbrandenburg/runraft/internal/session"
)

func (m *Manager) worker(name, command string, args []string, out, errw io.Writer) int {
	if m.Worker != nil {
		return m.Worker(name, command, args, out, errw)
	}
	return m.client(out, errw).Main(append([]string{"--instance", name, command}, args...))
}

// batch runs one worker per name in parallel. A single worker streams its
// progress live; several are captured and printed grouped, in order.
func (m *Manager) batch(names []string, command string, args ...string) int {
	if len(names) == 0 {
		return 0
	}
	fmt.Fprintf(m.Out, "%s: %s\n", command, strings.Join(names, ", "))
	codes := make([]int, len(names))
	outputs := make([]bytes.Buffer, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		if len(names) == 1 {
			codes[i] = m.worker(name, command, args, m.Out, m.Err)
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = m.worker(name, command, args, &outputs[i], &outputs[i])
		}()
	}
	wg.Wait()
	var failed []string
	for i, name := range names {
		status := "OK"
		if codes[i] != 0 {
			status = "FAILED"
			failed = append(failed, name)
		}
		fmt.Fprintf(m.Out, "[%s] %s\n", name, status)
		if text := strings.TrimRight(outputs[i].String(), " \t\r\n"); text != "" {
			fmt.Fprintln(m.Out, text)
		}
	}
	if len(failed) > 0 {
		fmt.Fprintln(m.Err, "Failed: "+strings.Join(failed, ", ")+". Successful instances and unresolved session state are retained.")
		return 1
	}
	return 0
}

// inventory merges ready instances into .runraft/inventory.json, or returns
// the one selected instance's own file.
func (m *Manager) inventory(names []string, selected bool) (string, error) {
	if _, err := session.ControlDirectory(); err != nil {
		return "", err
	}
	hosts := map[string]session.Host{}
	for _, name := range names {
		dir := m.instanceDir(name)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", err
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			if err := session.RequirePrivate(path, session.IsDir(path)); err != nil {
				return "", err
			}
		}
		if !session.IsFile(filepath.Join(dir, "ready")) {
			if selected {
				return "", errors.New(name + " has no ready inventory; run task up NAME=" + name)
			}
			continue
		}
		source := filepath.Join(dir, "inventory.json")
		if err := session.RequirePrivate(source, false); err != nil {
			return "", err
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return "", err
		}
		var inv session.Inventory
		if err := json.Unmarshal(data, &inv); err != nil {
			return "", err
		}
		if _, ok := inv.All.Hosts[name]; !ok || len(inv.All.Hosts) != 1 {
			return "", errors.New("Inventory name mismatch for " + name)
		}
		hosts[name] = inv.All.Hosts[name]
	}
	if len(hosts) == 0 {
		return "", errors.New("No ready instances. Run task up first.")
	}
	if selected {
		return filepath.Join(m.instanceDir(names[0]), "inventory.json"), nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(session.Inventory{All: session.InventoryAll{Hosts: hosts}}); err != nil {
		return "", err
	}
	tmp, target := filepath.Join(m.base(), "inventory.tmp"), filepath.Join(m.base(), "inventory.json")
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return "", err
	}
	return target, os.Rename(tmp, target)
}
