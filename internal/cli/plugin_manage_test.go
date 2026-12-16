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

// publish adds version of plugin name to the test registry. corrupt publishes a
// package whose bytes do not match the advertised checksum.
func (e *env) publish(name, version string, corrupt bool) {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.dist, name+"-1.0.0.json"))
	if err != nil {
		e.t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		e.t.Fatal(err)
	}
	doc["version"] = version
	pkg, _ := json.Marshal(doc)
	sha := registry.SHA256Hex(pkg)
	if corrupt {
		pkg = append(pkg, ' ')
	}
	file := name + "-" + version + ".json"
	if err := os.WriteFile(filepath.Join(e.dist, file), pkg, 0o644); err != nil {
		e.t.Fatal(err)
	}
	ixb, _ := os.ReadFile(filepath.Join(e.dist, "index.json"))
	ix, err := registry.DecodeIndex(ixb)
	if err != nil {
		e.t.Fatal(err)
	}
	for i := range ix.Plugins {
		if ix.Plugins[i].Name == name {
			ix.Plugins[i].Versions = append(ix.Plugins[i].Versions, registry.IndexVersion{
				Version: version, PluginAPIVersion: 1, URL: file, SHA256: sha, Size: int64(len(pkg))})
		}
	}
	out, _ := json.Marshal(ix)
	if err := os.WriteFile(filepath.Join(e.dist, "index.json"), out, 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) installedVersions() map[string]string {
	e.t.Helper()
	st, err := registry.NewStore(e.dirs()).ReadState()
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string]string{}
	for _, p := range st.Plugins {
		out[p.Name] = p.Version
	}
	return out
}

func TestUpdatePlugins(t *testing.T) {
	e := newEnv(t)
	e.mustRun("init", "--plugins", "docker,kubectl", "--yes")
	out := e.mustRun("update", "plugins")
	if !strings.Contains(out, "docker 1.0.0 is up to date") || !strings.Contains(out, "kubectl 1.0.0 is up to date") {
		t.Fatalf("out %q", out)
	}
	e.publish("docker", "1.1.0", false)
	out = e.mustRun("update", "plugins", "docker")
	if !strings.Contains(out, "docker 1.0.0 → 1.1.0") {
		t.Fatalf("out %q", out)
	}
	if v := e.installedVersions(); v["docker"] != "1.1.0" || v["kubectl"] != "1.0.0" {
		t.Fatalf("versions %v", v)
	}
	// Old package file was garbage-collected: one file per plugin.
	files, _ := filepath.Glob(filepath.Join(e.dirs().Plugins(), "docker@*.json"))
	if len(files) != 1 || !strings.Contains(files[0], "docker@1.1.0") {
		t.Fatalf("package files %v", files)
	}
}

func TestUpdateContinuesOnErrorAndFailsExitCode(t *testing.T) {
	e := newEnv(t)
	e.mustRun("init", "--plugins", "docker,kubectl", "--yes")
	e.publish("docker", "1.1.0", true) // tampered
	e.publish("kubectl", "1.2.0", false)
	code := e.run("update", "plugins")
	if code != core.ExitCodeVerification {
		t.Fatalf("exit %d (stdout %q stderr %q)", code, e.lastOut, e.lastErr)
	}
	if !strings.Contains(e.lastErr, "docker") || !strings.Contains(e.lastErr, "kept 1.0.0") || !strings.Contains(e.lastOut, "kubectl 1.0.0 → 1.2.0") {
		t.Fatalf("stdout %q stderr %q", e.lastOut, e.lastErr)
	}
	if v := e.installedVersions(); v["docker"] != "1.0.0" || v["kubectl"] != "1.2.0" {
		t.Fatalf("versions %v", v)
	}
	if code := e.run("update", "plugins", "helm"); code != core.ExitCodeNotFound {
		t.Fatalf("unknown plugin exit %d", code)
	}
}

func TestUpdateOfflineMentionsFile(t *testing.T) {
	e := newEnv(t)
	e.mustRun("init", "--plugins", "docker", "--yes")
	e.srv.Close()
	code := e.run("update", "plugins")
	if code != core.ExitCodeNetwork || !strings.Contains(e.lastErr, "--file") {
		t.Fatalf("exit %d stderr %q", code, e.lastErr)
	}
	code = e.run("add", "plugin", "kubectl")
	if code != core.ExitCodeNetwork || !strings.Contains(e.lastErr, "--file") {
		t.Fatalf("add offline: exit %d stderr %q", code, e.lastErr)
	}
	if v := e.installedVersions(); v["docker"] != "1.0.0" || len(v) != 1 {
		t.Fatalf("state changed offline: %v", v)
	}
}

func TestRemovePlugin(t *testing.T) {
	e := newEnv(t)
	e.mustRun("init", "--plugins", "docker,kubectl", "--yes")
	if err := os.WriteFile(e.dirs().ProfileFile(), []byte(`{"schema_version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out := e.mustRun("remove", "plugin", "kubectl")
	if !strings.Contains(out, "removed kubectl") {
		t.Fatalf("out %q", out)
	}
	if got := e.installedNames(); !reflect.DeepEqual(got, []string{"docker"}) {
		t.Fatalf("installed %v", got)
	}
	if files, _ := filepath.Glob(filepath.Join(e.dirs().Plugins(), "kubectl@*")); len(files) != 0 {
		t.Fatalf("package left behind: %v", files)
	}
	if _, err := os.Stat(e.dirs().ProfileFile()); err != nil {
		t.Fatal("learning data removed")
	}
	if code := e.run("remove", "plugin", "kubectl"); code != core.ExitCodeNotFound {
		t.Fatalf("second remove exit %d", code)
	}
	if code := e.run("remove", "plugin"); code != core.ExitCodeUsage {
		t.Fatalf("missing arg exit %d", code)
	}
}

func TestFileInstalledPluginSkippedByUpdate(t *testing.T) {
	e := newEnv(t)
	f := filepath.Join(e.dist, "docker-1.0.0.json")
	b, _ := os.ReadFile(f)
	e.mustRun("add", "plugin", "--file", f, "--sha256", registry.SHA256Hex(b))
	out := e.mustRun("update", "plugins")
	if !strings.Contains(out, "docker 1.0.0 is up to date") {
		t.Fatalf("out %q", out)
	}
}
