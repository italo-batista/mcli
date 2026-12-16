package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/registry"
)

func TestInitDockerOnly(t *testing.T) {
	e := newEnv(t)
	out := e.mustRun("init", "--plugins", "docker", "--yes")
	if !strings.Contains(out, "✓ installed docker 1.0.0") || !strings.Contains(out, "docker ps -a --format {{json .}}") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	if got := e.installedNames(); !reflect.DeepEqual(got, []string{"docker"}) {
		t.Fatalf("installed %v", got)
	}
	e.mustRun("list", "plugins", "--json")
	var l struct {
		Plugins []struct {
			Name, Installed, Latest string
			Active                  bool
		}
	}
	if err := json.Unmarshal([]byte(e.lastOut), &l); err != nil {
		t.Fatal(err)
	}
	if len(l.Plugins) != 2 || l.Plugins[0].Name != "docker" || !l.Plugins[0].Active ||
		l.Plugins[1].Name != "kubectl" || l.Plugins[1].Installed != "" || l.Plugins[1].Latest != "1.0.0" {
		t.Fatalf("list %+v", l)
	}
	// Human output.
	out = e.mustRun("list", "plugins")
	if !strings.Contains(out, "kubectl") || !strings.Contains(out, "available") {
		t.Fatalf("list output:\n%s", out)
	}
}

func TestInitInteractiveSelectionAndRemoval(t *testing.T) {
	e := newEnv(t)
	e.isTTY = true
	e.stdin = "1,2\n"
	e.mustRun("init")
	if got := e.installedNames(); !reflect.DeepEqual(got, []string{"docker", "kubectl"}) {
		t.Fatalf("installed %v", got)
	}
	// Re-run: keep docker only, confirm removal of kubectl.
	e.stdin = "docker\ny\n"
	out := e.mustRun("init")
	if !strings.Contains(out, "[x] 1) docker") || !strings.Contains(out, "removed kubectl") {
		t.Fatalf("output:\n%s", out)
	}
	if got := e.installedNames(); !reflect.DeepEqual(got, []string{"docker"}) {
		t.Fatalf("installed %v", got)
	}
}

func TestInitWithoutTTYNeedsFlags(t *testing.T) {
	e := newEnv(t)
	if code := e.run("init"); code != core.ExitCodeUsage || !strings.Contains(e.lastErr, "--plugins") {
		t.Fatalf("code %d err %s", code, e.lastErr)
	}
}

func TestAddPluginTamperedRefused(t *testing.T) {
	e := newEnv(t)
	f := filepath.Join(e.dist, "kubectl-1.0.0.json")
	b, _ := os.ReadFile(f)
	_ = os.WriteFile(f, append(b, ' '), 0o644)
	code := e.run("add", "plugin", "kubectl")
	if code != core.ExitCodeVerification || !strings.Contains(e.lastErr, "checksum mismatch") {
		t.Fatalf("code %d err %s", code, e.lastErr)
	}
	if len(e.installedNames()) != 0 {
		t.Fatal("tampered plugin installed")
	}
}

func TestAddPluginUnknown(t *testing.T) {
	e := newEnv(t)
	code := e.run("add", "plugin", "kubctl")
	if code != core.ExitCodeNotFound || !strings.Contains(e.lastErr, "kubectl") {
		t.Fatalf("code %d err %s", code, e.lastErr)
	}
}

func TestAddPluginWarnsWhenBinaryMissing(t *testing.T) {
	e := newEnv(t)
	e.runner.SetMissing("kubectl", true)
	e.mustRun("add", "plugin", "kubectl")
	if !strings.Contains(e.lastErr, "kubectl is not on your PATH") {
		t.Fatalf("stderr %s", e.lastErr)
	}
	e.mustRun("list", "plugins")
	if !strings.Contains(e.lastOut, "binary missing") {
		t.Fatalf("list:\n%s", e.lastOut)
	}
}

func TestListPluginsOffline(t *testing.T) {
	e := newEnv(t)
	e.mustRun("add", "plugin", "docker")
	e.srv.Close()
	code := e.run("list", "plugins")
	if code != 0 || !strings.Contains(e.lastErr, "registry unreachable") || !strings.Contains(e.lastOut, "docker") || !strings.Contains(e.lastOut, "kubectl") {
		t.Fatalf("code %d\nout %s\nerr %s", code, e.lastOut, e.lastErr)
	}
	if code := e.run("add", "plugin", "kubectl"); code != core.ExitCodeNetwork || !strings.Contains(e.lastErr, "--file") {
		t.Fatalf("offline add: code %d err %s", code, e.lastErr)
	}
}

func TestAddPluginFromFile(t *testing.T) {
	e := newEnv(t)
	f := filepath.Join(e.dist, "kubectl-1.0.0.json")
	b, _ := os.ReadFile(f)
	if code := e.run("add", "plugin", "--file", f); code != core.ExitCodeUsage {
		t.Fatalf("missing --sha256 accepted: %d", code)
	}
	if code := e.run("add", "plugin", "--file", f, "--sha256", strings.Repeat("0", 64)); code != core.ExitCodeVerification {
		t.Fatalf("wrong sha accepted: %d", code)
	}
	e.mustRun("add", "plugin", "--file", f, "--sha256", registry.SHA256Hex(b))
	if got := e.installedNames(); !reflect.DeepEqual(got, []string{"kubectl"}) {
		t.Fatalf("installed %v", got)
	}
}
