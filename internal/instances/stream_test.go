package instances

import (
	"bytes"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// lockedBuffer lets the test read progress while a worker still writes.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func gatedWorker(ack chan struct{}) func(string, string, []string, io.Writer, io.Writer) int {
	return func(_, _ string, _ []string, out, errw io.Writer) int {
		io.WriteString(errw, "progress-marker\n")
		io.WriteString(out, "stdout-marker\n")
		select {
		case <-ack:
		case <-time.After(30 * time.Second):
			return 3
		}
		io.WriteString(errw, "finished\n")
		return 0
	}
}

func TestSingleWorkerProgressIsVisibleBeforeCompletion(t *testing.T) {
	out, errw := &lockedBuffer{}, &lockedBuffer{}
	m := New(t.TempDir())
	m.Out, m.Err = out, errw
	ack := make(chan struct{})
	m.Worker = gatedWorker(ack)
	done := make(chan int)
	go func() { done <- m.batch([]string{"solo"}, "ensure", "60") }()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(errw.String(), "progress-marker\n") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if errw.String() != "progress-marker\n" {
		t.Fatalf("stderr = %q", errw.String())
	}
	select {
	case <-done:
		t.Fatal("batch finished before acknowledgement")
	default:
	}
	close(ack)
	if code := <-done; code != 0 {
		t.Fatalf("code = %d", code)
	}
	if errw.String() != "progress-marker\nfinished\n" || out.String() != "ensure: solo\nstdout-marker\n[solo] OK\n" {
		t.Fatalf("out = %q err = %q", out.String(), errw.String())
	}
}

func TestMultipleWorkersKeepCapturedGroupedOutput(t *testing.T) {
	out, errw := &bytes.Buffer{}, &bytes.Buffer{}
	m := New(t.TempDir())
	m.Out, m.Err = out, errw
	ack := make(chan struct{})
	close(ack)
	m.Worker = gatedWorker(ack)
	if code := m.batch([]string{"one", "two"}, "ensure", "60"); code != 0 {
		t.Fatalf("code = %d", code)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if errw.Len() != 0 || lines[0] != "ensure: one, two" || lines[1] != "[one] OK" {
		t.Fatalf("out = %q err = %q", out.String(), errw.String())
	}
	count := func(s string) (n int) {
		for _, l := range lines {
			if l == s {
				n++
			}
		}
		return
	}
	if count("progress-marker") != 2 || count("finished") != 2 || strings.Index(out.String(), "[one] OK") > strings.Index(out.String(), "[two] OK") {
		t.Fatalf("out = %q", out.String())
	}
}
