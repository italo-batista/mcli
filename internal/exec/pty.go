package exec

import (
	"errors"
	"fmt"
	"io"
	"os"
	osexec "os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/muesli/cancelreader"
	"golang.org/x/term"
)

// TailSize is the size of the in-memory output ring kept for signal extraction.
const TailSize = 64 << 10

// ExitNotFound is the exit code reported when the program cannot be started.
const ExitNotFound = 127

// PTYCommand runs one command line of the interactive session inside a pseudo-terminal,
// giving it the full TTY (colors, line editing, `exec -it`, `logs -f`). It implements
// bubbletea's ExecCommand interface: the session releases the terminal, calls Run, and
// restores the terminal afterwards.
//
// The child is the leader of its own session with the PTY as controlling terminal, so
// Ctrl-C / Ctrl-\ typed by the user reach only the child, never mcli. Ctrl-Z is not
// forwarded: suspending the child would leave the session waiting forever.
type PTYCommand struct {
	Argv []string
	Dir  string
	Env  []string // nil = inherit

	// Results, valid after Run returns.
	ExitCode int
	Duration time.Duration
	StartErr error

	stdin  io.Reader
	stdout io.Writer
	tail   ring
}

// SetStdin implements tea.ExecCommand.
func (c *PTYCommand) SetStdin(r io.Reader) { c.stdin = r }

// SetStdout implements tea.ExecCommand.
func (c *PTYCommand) SetStdout(w io.Writer) { c.stdout = w }

// SetStderr implements tea.ExecCommand. Output and errors share the PTY.
func (c *PTYCommand) SetStderr(io.Writer) {}

// Tail returns the last TailSize bytes of output (memory only, never persisted).
func (c *PTYCommand) Tail() []byte { return c.tail.bytes() }

// Run executes the command and always returns nil for command failures: the exit
// status is reported in ExitCode (127 when the program could not be started).
func (c *PTYCommand) Run() error {
	if c.stdin == nil {
		c.stdin = os.Stdin
	}
	if c.stdout == nil {
		c.stdout = os.Stdout
	}
	start := time.Now()
	defer func() { c.Duration = time.Since(start) }()
	if len(c.Argv) == 0 {
		return errors.New("empty command")
	}
	path, err := osexec.LookPath(c.Argv[0])
	if err != nil {
		c.fail(fmt.Errorf("%s: command not found", c.Argv[0]))
		return nil
	}
	cmd := osexec.Command(path, c.Argv[1:]...)
	cmd.Args[0] = c.Argv[0]
	cmd.Dir, cmd.Env = c.Dir, c.Env

	inFile, _ := c.stdin.(*os.File)
	isTTY := inFile != nil && term.IsTerminal(int(inFile.Fd()))
	var size *pty.Winsize
	if isTTY {
		size, _ = pty.GetsizeFull(inFile)
	}
	if size == nil {
		size = &pty.Winsize{Rows: 24, Cols: 80}
	}
	ptmx, err := pty.StartWithSize(cmd, size) // Setsid + Setctty
	if err != nil {
		c.fail(err)
		return nil
	}
	defer func() { _ = ptmx.Close() }()

	if isTTY {
		if old, err := term.MakeRaw(int(inFile.Fd())); err == nil {
			defer func() { _ = term.Restore(int(inFile.Fd()), old) }()
		}
		winch := make(chan os.Signal, 1)
		signal.Notify(winch, syscall.SIGWINCH)
		defer func() {
			signal.Stop(winch)
			close(winch) // ends the forwarding goroutine (no sender after Stop)
		}()
		go func() {
			for range winch {
				_ = pty.InheritSize(inFile, ptmx)
			}
		}()
	}

	// Input: a cancelable reader so no goroutine keeps stealing keystrokes after the
	// child exits. On macOS kqueue cannot wait on terminals, so cancelreader only works
	// with the select-based reader it picks for "/dev/tty": read the terminal through
	// /dev/tty (same device as stdin) whenever stdin is the controlling terminal.
	input := c.stdin
	if isTTY && inFile.Name() != "/dev/tty" {
		if tty, err := os.Open("/dev/tty"); err == nil {
			defer func() { _ = tty.Close() }()
			input = tty
		}
	}
	var inWG sync.WaitGroup
	cr, crErr := cancelreader.NewReader(input)
	if crErr == nil {
		inWG.Add(1)
		go func() {
			defer inWG.Done()
			copyInput(ptmx, cr)
		}()
	}

	// Output: tee PTY output to the terminal and the tail ring.
	outDone := make(chan struct{})
	go func() {
		defer close(outDone)
		_, _ = io.Copy(io.MultiWriter(c.stdout, &c.tail), ptmx)
	}()

	waitErr := cmd.Wait()
	c.ExitCode = exitCode(cmd, waitErr)

	// Drain remaining output (EIO once every holder of the slave side is gone); bound it
	// in case a grandchild keeps the PTY open.
	select {
	case <-outDone:
	case <-time.After(500 * time.Millisecond):
		_ = ptmx.Close()
		<-outDone
	}
	if crErr == nil {
		cr.Cancel()
		inWG.Wait()
		_ = cr.Close()
	}
	return nil
}

func (c *PTYCommand) fail(err error) {
	c.StartErr = err
	c.ExitCode = ExitNotFound
	msg := []byte("mcli: " + err.Error() + "\r\n")
	_, _ = c.stdout.Write(msg)
	_, _ = c.tail.Write(msg)
}

// copyInput forwards keystrokes to the PTY, dropping Ctrl-Z (0x1a).
func copyInput(dst io.Writer, src io.Reader) {
	buf := make([]byte, 1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			out := buf[:0]
			for _, b := range buf[:n] {
				if b != 0x1a {
					out = append(out, b)
				}
			}
			if len(out) > 0 {
				if _, werr := dst.Write(out); werr != nil {
					return
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func exitCode(cmd *osexec.Cmd, err error) int {
	if err == nil {
		return 0
	}
	if st, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && st.Signaled() {
		return 128 + int(st.Signal())
	}
	var ee *osexec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return 1
}

// ring keeps the last TailSize bytes written.
type ring struct {
	mu  sync.Mutex
	buf []byte
}

func (r *ring) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, p...)
	if over := len(r.buf) - TailSize; over > 0 {
		r.buf = append(r.buf[:0], r.buf[over:]...)
	}
	return len(p), nil
}

func (r *ring) bytes() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.buf...)
}
