// Package exec runs target CLIs: a non-interactive Runner used by entity probes
// (argv only, never a shell) and a PTY-backed command for the interactive session.
package exec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	osexec "os/exec"
	"syscall"
	"time"

	"github.com/italo-batista/mcli/internal/core"
)

// MaxOutput caps captured stdout/stderr of probe commands.
const MaxOutput = 8 << 20

// Runner is the os/exec implementation of core.Runner.
type Runner struct {
	// Env overrides the environment when non-nil.
	Env []string
}

var _ core.Runner = Runner{}

// limitedBuffer stops accepting data after max bytes and flags truncation.
type limitedBuffer struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room < len(p) {
		if room > 0 {
			l.buf.Write(p[:room])
		}
		l.truncated = true
		return len(p), nil
	}
	return l.buf.Write(p)
}

// Run executes argv without a shell. On context cancellation the whole process
// group is killed so no orphaned children survive.
func (r Runner) Run(ctx context.Context, argv []string) ([]byte, []byte, error) {
	if len(argv) == 0 {
		return nil, nil, errors.New("empty argv")
	}
	path, err := osexec.LookPath(argv[0])
	if err != nil {
		return nil, nil, err
	}
	cmd := osexec.CommandContext(ctx, path, argv[1:]...)
	cmd.Env = r.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 500 * time.Millisecond
	stdout := &limitedBuffer{max: MaxOutput}
	stderr := &limitedBuffer{max: 64 << 10}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err = cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return stdout.buf.Bytes(), stderr.buf.Bytes(), ctxErr
	}
	if err == nil && stdout.truncated {
		err = fmt.Errorf("output larger than %d bytes", MaxOutput)
	}
	return stdout.buf.Bytes(), stderr.buf.Bytes(), err
}

// LookPath resolves bin on PATH.
func (Runner) LookPath(bin string) (string, error) { return osexec.LookPath(bin) }
