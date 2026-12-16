package exec_test

import (
	"bytes"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	mexec "github.com/italo-batista/mcli/internal/exec"
	"github.com/italo-batista/mcli/internal/testutil"
)

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timeout waiting for condition")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// ptyRun runs argv with a pipe as stdin; feed writes to the pipe while the command runs.
func ptyRun(t *testing.T, argv []string, feed func(w io.Writer, out *syncBuf)) (*mexec.PTYCommand, *syncBuf, *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	out := &syncBuf{}
	c := &mexec.PTYCommand{Argv: argv}
	c.SetStdin(r)
	c.SetStdout(out)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := c.Run(); err != nil {
			t.Error(err)
		}
	}()
	if feed != nil {
		feed(w, out)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("command did not finish")
	}
	return c, out, w
}

func fakePath(t *testing.T) {
	dir := testutil.BuildFakeCLI(t, "docker", "kubectl")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/bin:/usr/bin")
	t.Setenv("FAKECLI_SCENARIO", "crashloop")
}

func TestPTYExitCodeAndTail(t *testing.T) {
	fakePath(t)
	c, out, _ := ptyRun(t, []string{"kubectl", "describe", "pod", "missing"}, nil)
	if c.ExitCode != 1 {
		t.Fatalf("exit %d", c.ExitCode)
	}
	if !strings.Contains(string(c.Tail()), "NotFound") || !strings.Contains(out.String(), "NotFound") {
		t.Fatalf("tail %q out %q", c.Tail(), out.String())
	}
	c, _, _ = ptyRun(t, []string{"kubectl", "get", "pods"}, nil)
	if c.ExitCode != 0 || !strings.Contains(string(c.Tail()), "CrashLoopBackOff") {
		t.Fatalf("exit %d tail %q", c.ExitCode, c.Tail())
	}
}

func TestPTYInteractive(t *testing.T) {
	fakePath(t)
	c, out, _ := ptyRun(t, []string{"docker", "exec", "-it", "api", "sh"}, func(w io.Writer, out *syncBuf) {
		waitFor(t, func() bool { return strings.Contains(out.String(), "/ # ") })
		_, _ = w.Write([]byte("hel\x1alo\n")) // Ctrl-Z is dropped, never suspends
		waitFor(t, func() bool { return strings.Contains(out.String(), "echo: hello") })
		_, _ = w.Write([]byte("exit\n"))
	})
	if c.ExitCode != 0 {
		t.Fatalf("exit %d output %q", c.ExitCode, out.String())
	}
}

func TestPTYStreamingInterruptedByCtrlC(t *testing.T) {
	fakePath(t)
	c, out, _ := ptyRun(t, []string{"kubectl", "logs", "-f", "api"}, func(w io.Writer, out *syncBuf) {
		waitFor(t, func() bool { return strings.Contains(out.String(), "log line") })
		_, _ = w.Write([]byte{0x03}) // Ctrl-C goes to the child through the PTY
	})
	if c.ExitCode != 130 {
		t.Fatalf("exit %d output %q", c.ExitCode, out.String())
	}
}

func TestPTYCommandNotFound(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	c, out, _ := ptyRun(t, []string{"nope-cli", "x"}, nil)
	if c.ExitCode != mexec.ExitNotFound || c.StartErr == nil || !strings.Contains(out.String(), "command not found") {
		t.Fatalf("exit %d err %v out %q", c.ExitCode, c.StartErr, out.String())
	}
}

func TestPTYTailBounded(t *testing.T) {
	c, _, _ := ptyRun(t, []string{"/bin/sh", "-c", "head -c 300000 /dev/zero | tr '\\000' a; echo END"}, nil)
	tail := c.Tail()
	if len(tail) != mexec.TailSize || !strings.Contains(string(tail), "END") {
		t.Fatalf("tail len %d", len(tail))
	}
}

func TestPTYNoKeystrokeTheftAfterExit(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	c := &mexec.PTYCommand{Argv: []string{"/bin/sh", "-c", "exit 3"}}
	c.SetStdin(r)
	c.SetStdout(io.Discard)
	if err := c.Run(); err != nil || c.ExitCode != 3 {
		t.Fatalf("exit %d err %v", c.ExitCode, err)
	}
	if _, err := w.Write([]byte("after\n")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 16)
	_ = r.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err := r.Read(buf)
	if err != nil || string(buf[:n]) != "after\n" {
		t.Fatalf("keystrokes stolen: %q %v", buf[:n], err)
	}
}

func TestPTYWorkDirAndEnv(t *testing.T) {
	dir := t.TempDir()
	r, w, _ := os.Pipe()
	defer r.Close()
	defer w.Close()
	out := &syncBuf{}
	c := &mexec.PTYCommand{Argv: []string{"/bin/sh", "-c", "pwd -P; echo $MCLI_X"}, Dir: dir, Env: []string{"MCLI_X=yes", "PATH=/bin:/usr/bin"}}
	c.SetStdin(r)
	c.SetStdout(out)
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "yes") || !strings.Contains(out.String(), dir[strings.LastIndex(dir, "/"):]) {
		t.Fatalf("output %q", out.String())
	}
}
