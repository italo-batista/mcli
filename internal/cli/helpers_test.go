package cli_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/cli"
	"github.com/italo-batista/mcli/internal/paths"
	"github.com/italo-batista/mcli/internal/registry"
	"github.com/italo-batista/mcli/internal/testutil"
)

// env is an isolated mcli environment with a registry built from registry-seed.
type env struct {
	t       *testing.T
	home    string
	dist    string
	srv     *httptest.Server
	runner  *testutil.FakeRunner
	stdin   string
	isTTY   bool
	lastOut string
	lastErr string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, home: t.TempDir(), dist: t.TempDir(), runner: testutil.NewFakeRunner()}
	t.Setenv("MCLI_HOME", e.home)
	if _, err := registry.BuildDist(filepath.Join(testutil.RepoRoot(t), "registry-seed", "plugins"), e.dist, "", time.Unix(0, 0).UTC()); err != nil {
		t.Fatal(err)
	}
	e.srv = httptest.NewServer(http.FileServer(http.Dir(e.dist)))
	t.Cleanup(e.srv.Close)
	// Write config directly: tests must never reach the real default registry.
	cfg := "schema_version: 1\nregistry:\n  url: " + e.srv.URL + "/index.json\n"
	if err := os.MkdirAll(e.dirs().Config, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.dirs().ConfigFile(), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) dirs() paths.Dirs { return paths.Under(e.home) }

func (e *env) run(args ...string) int {
	e.t.Helper()
	var out, errb bytes.Buffer
	a := cli.NewApp(cli.BuildInfo{Version: "test"})
	a.Out, a.Err, a.In = &out, &errb, strings.NewReader(e.stdin)
	a.IsTTY = func() bool { return e.isTTY }
	a.Runner = e.runner
	a.HTTP = &http.Client{Timeout: 2 * time.Second}
	code := cli.Run(a, args)
	e.lastOut, e.lastErr = out.String(), errb.String()
	return code
}

func (e *env) mustRun(args ...string) string {
	e.t.Helper()
	if code := e.run(args...); code != 0 {
		e.t.Fatalf("mcli %v exited %d\nstdout: %s\nstderr: %s", args, code, e.lastOut, e.lastErr)
	}
	return e.lastOut
}

func (e *env) installedNames() []string {
	b, err := os.ReadFile(e.dirs().InstalledFile())
	if err != nil {
		return nil
	}
	var names []string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, `"name"`) {
			names = append(names, strings.Trim(strings.TrimSpace(strings.SplitN(l, ":", 2)[1]), `",`))
		}
	}
	return names
}
