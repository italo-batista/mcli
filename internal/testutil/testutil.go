// Package testutil provides test doubles shared by mcli tests: a scripted fake
// core.Runner, an isolated MCLI_HOME and a builder for the fake target CLI.
package testutil

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/paths"
)

// Response is a scripted Runner result.
type Response struct {
	Stdout []byte
	Stderr []byte
	Err    error
	Delay  time.Duration
}

// FakeRunner is a scripted core.Runner keyed by the space-joined argv.
type FakeRunner struct {
	mu        sync.Mutex
	Responses map[string]Response
	Missing   map[string]bool // binaries reported as not on PATH
	Calls     []string
}

// NewFakeRunner returns an empty FakeRunner.
func NewFakeRunner() *FakeRunner {
	return &FakeRunner{Responses: map[string]Response{}, Missing: map[string]bool{}}
}

// Set scripts the response for argv.
func (f *FakeRunner) Set(argv []string, r Response) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Responses[strings.Join(argv, " ")] = r
}

// SetMissing marks a binary as missing (or present again).
func (f *FakeRunner) SetMissing(bin string, missing bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Missing[bin] = missing
}

// CallCount returns how many times argv was run.
func (f *FakeRunner) CallCount(argv []string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := strings.Join(argv, " ")
	n := 0
	for _, c := range f.Calls {
		if c == key {
			n++
		}
	}
	return n
}

// Run implements core.Runner.
func (f *FakeRunner) Run(ctx context.Context, argv []string) ([]byte, []byte, error) {
	key := strings.Join(argv, " ")
	f.mu.Lock()
	f.Calls = append(f.Calls, key)
	missing := f.Missing[argv[0]]
	r, ok := f.Responses[key]
	f.mu.Unlock()
	if missing {
		return nil, nil, &exec.Error{Name: argv[0], Err: exec.ErrNotFound}
	}
	if !ok {
		return nil, []byte("unexpected command: " + key), errors.New("exit status 1")
	}
	if r.Delay > 0 {
		select {
		case <-time.After(r.Delay):
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	return r.Stdout, r.Stderr, r.Err
}

// LookPath implements core.Runner.
func (f *FakeRunner) LookPath(bin string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Missing[bin] {
		return "", &exec.Error{Name: bin, Err: exec.ErrNotFound}
	}
	return "/fake/bin/" + bin, nil
}

// Home creates an isolated MCLI_HOME for the test and returns its directories.
func Home(t testing.TB) paths.Dirs {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("MCLI_HOME", dir)
	d := paths.Under(dir)
	if err := d.Ensure(); err != nil {
		t.Fatal(err)
	}
	return d
}

// RepoRoot returns the repository root (directory containing go.mod).
func RepoRoot(t testing.TB) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

// ReadFile reads a file relative to the repository root.
func ReadFile(t testing.TB, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(RepoRoot(t), rel))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// BuildFakeCLI compiles internal/testutil/fakecli into dir under each given name
// (e.g. "docker", "kubectl") and returns dir, suitable for prepending to PATH.
func BuildFakeCLI(t testing.TB, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "fakecli")
	cmd := exec.Command("go", "build", "-o", bin, "./internal/testutil/fakecli")
	cmd.Dir = RepoRoot(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fakecli: %v\n%s", err, out)
	}
	for _, n := range names {
		if err := os.Link(bin, filepath.Join(dir, n)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
