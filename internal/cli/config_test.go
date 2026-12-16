package cli_test

import (
	"strings"
	"testing"

	"github.com/italo-batista/mcli/internal/core"
)

func TestConfigPersistsAcrossProcesses(t *testing.T) {
	e := newEnv(t)
	if out := e.mustRun("config", "set", "cache.ttl", "10s"); strings.TrimSpace(out) != "cache.ttl = 10s" {
		t.Fatalf("set output %q", out)
	}
	e.mustRun("config", "set", "suggestions.max", "3")
	// Each run builds a fresh App + cobra root, like a new process.
	if out := e.mustRun("config", "get", "cache.ttl"); strings.TrimSpace(out) != "10s" {
		t.Fatalf("get %q", out)
	}
	list := e.mustRun("config", "list")
	for _, want := range []string{"cache.ttl = 10s\n", "suggestions.max = 3\n", "probe.timeout = 1500ms  (default)", "recommender.model = default  (default)"} {
		if !strings.Contains(list, want) {
			t.Fatalf("list missing %q:\n%s", want, list)
		}
	}
	if all := e.mustRun("config", "get"); all != list {
		t.Fatalf("config get without key differs from list:\n%s\n%s", all, list)
	}
}

func TestConfigInvalidValuesRejectedAndUnchanged(t *testing.T) {
	e := newEnv(t)
	e.mustRun("config", "set", "cache.ttl", "10s")
	before := e.mustRun("config", "list")
	for _, c := range [][2]string{
		{"cache.ttl", "abc"}, {"cache.ttl", "0s"}, {"cache.ttl", "1h"},
		{"registry.url", "http://example.com/index.json"}, {"registry.url", "not a url"},
		{"suggestions.max", "9"}, {"history.enabled", "maybe"}, {"probe.timeout", "-1s"},
	} {
		if code := e.run("config", "set", c[0], c[1]); code != core.ExitCodeUsage {
			t.Errorf("set %s=%s: exit %d", c[0], c[1], code)
		}
	}
	if after := e.mustRun("config", "list"); after != before {
		t.Fatalf("config changed by invalid sets:\n%s\n%s", before, after)
	}
}

func TestConfigUnknownModelListsDefault(t *testing.T) {
	e := newEnv(t)
	code := e.run("config", "set", "recommender.model", "gpt-4")
	if code != core.ExitCodeUsage || !strings.Contains(e.lastErr, "default") {
		t.Fatalf("exit %d stderr %q", code, e.lastErr)
	}
	e.mustRun("config", "set", "recommender.model", "default")
}

func TestConfigUnknownKey(t *testing.T) {
	e := newEnv(t)
	if code := e.run("config", "get", "nope"); code != core.ExitCodeNotFound || !strings.Contains(e.lastErr, "cache.ttl") {
		t.Fatalf("exit %d stderr %q", code, e.lastErr)
	}
	if code := e.run("config", "set", "nope", "1"); code != core.ExitCodeNotFound {
		t.Fatalf("exit %d", code)
	}
	if code := e.run("config", "set", "cache.ttl"); code != core.ExitCodeUsage {
		t.Fatalf("missing value exit %d", code)
	}
}

func TestConfigSetKeepsTestRegistry(t *testing.T) {
	e := newEnv(t)
	e.mustRun("config", "set", "history.enabled", "false")
	// Other keys written by the test harness survive a set.
	if out := e.mustRun("config", "get", "registry.url"); !strings.HasPrefix(out, e.srv.URL) {
		t.Fatalf("registry.url %q", out)
	}
}
