package cli_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/italo-batista/mcli/internal/cli"
	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/testutil"
)

func TestDoctorReport(t *testing.T) {
	e := newEnv(t)
	e.mustRun("init", "--plugins", "docker,kubectl", "--yes")
	e.runner.Set([]string{"docker", "ps", "-a", "--format", "{{json .}}"}, testutil.Response{Stdout: testutil.ReadFile(t, "internal/plugin/testdata/docker_ps.jsonl")})
	e.runner.Set([]string{"docker", "images", "--format", "{{.Repository}}:{{.Tag}}"}, testutil.Response{
		Stderr: []byte("Cannot connect to the Docker daemon at unix:///var/run/docker.sock"), Err: errors.New("exit status 1")})
	e.runner.SetMissing("kubectl", true)

	out := e.mustRun("doctor") // warnings do not fail
	for _, want := range []string{"✓ plugin docker", "✓ binary docker", "probe docker/container", "failing", "! probe docker/image", "! binary kubectl", "→ install kubectl"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	e.mustRun("doctor", "--json")
	var r cli.DoctorReport
	if err := json.Unmarshal([]byte(e.lastOut), &r); err != nil {
		t.Fatalf("json: %v\n%s", err, e.lastOut)
	}
	if r.Version != "test" || r.Paths["config"] == "" || len(r.Checks) < 5 {
		t.Fatalf("report %+v", r)
	}
}

func TestDoctorFailsOnTamperedPlugin(t *testing.T) {
	e := newEnv(t)
	e.mustRun("init", "--plugins", "docker", "--yes")
	files, _ := filepath.Glob(filepath.Join(e.dirs().Plugins(), "docker@*.json"))
	if len(files) != 1 {
		t.Fatalf("files %v", files)
	}
	if err := os.WriteFile(files[0], []byte(`{"tampered":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := e.run("doctor"); code != core.ExitCodeGeneric || !strings.Contains(e.lastOut, "✗ plugin") {
		t.Fatalf("exit %d out %q", code, e.lastOut)
	}
}

func TestDoctorWithoutPlugins(t *testing.T) {
	e := newEnv(t)
	out := e.mustRun("doctor")
	if !strings.Contains(out, "no plugins installed") {
		t.Fatalf("out %q", out)
	}
}

func TestVersion(t *testing.T) {
	e := newEnv(t)
	out := e.mustRun("version")
	if !strings.HasPrefix(out, "mcli test (commit unknown") || !strings.Contains(out, "plugin API "+string(rune('0'+plugin.APIVersion))) {
		t.Fatalf("out %q", out)
	}
}
