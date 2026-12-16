package exec_test

import (
	"context"
	"errors"
	osexec "os/exec"
	"testing"
	"time"

	mexec "github.com/italo-batista/mcli/internal/exec"
	"github.com/italo-batista/mcli/internal/testutil"
)

func TestRunnerWithFakeCLI(t *testing.T) {
	dir := testutil.BuildFakeCLI(t, "docker", "kubectl")
	t.Setenv("PATH", dir)
	t.Setenv("FAKECLI_SCENARIO", "crashloop")
	r := mexec.Runner{}
	out, _, err := r.Run(context.Background(), []string{"kubectl", "get", "namespaces", "-o", "json"})
	if err != nil || len(out) == 0 {
		t.Fatalf("out=%q err=%v", out, err)
	}
	_, stderr, err := r.Run(context.Background(), []string{"docker", "logs", "nope"})
	if err == nil || len(stderr) == 0 {
		t.Fatalf("expected failure with stderr, got err=%v stderr=%q", err, stderr)
	}
	if _, err := r.LookPath("docker"); err != nil {
		t.Fatal(err)
	}
}

func TestRunnerBinaryMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, _, err := mexec.Runner{}.Run(context.Background(), []string{"kubectl", "version"})
	if !errors.Is(err, osexec.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestRunnerTimeoutKillsProcess(t *testing.T) {
	dir := testutil.BuildFakeCLI(t, "kubectl")
	t.Setenv("PATH", dir)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, err := mexec.Runner{}.Run(ctx, []string{"kubectl", "port-forward", "svc/web", "8080:80"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("process not killed promptly")
	}
}
