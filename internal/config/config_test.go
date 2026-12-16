package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/core"
)

func onlyDefault(name string) error {
	if name != "default" {
		return errors.New("available models: default")
	}
	return nil
}

func TestDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Model() != "default" || c.CacheTTL() != 5*time.Second || c.ProbeTimeout() != 1500*time.Millisecond ||
		c.SuggestionsMax() != 5 || !c.HistoryEnabled() || c.RegistryURL() != DefaultRegistryURL {
		t.Fatalf("unexpected defaults: %+v", c.All())
	}
}

func TestSetSaveLoadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	c, _ := Load(p)
	sets := map[string]string{
		"cache.ttl":       "10s",
		"probe.timeout":   "2s",
		"suggestions.max": "3",
		"history.enabled": "false",
		"registry.url":    "file:///tmp/reg/index.json",
	}
	for k, v := range sets {
		if err := c.Set(k, v); err != nil {
			t.Fatalf("set %s: %v", k, err)
		}
	}
	if err := c.Save(p); err != nil {
		t.Fatal(err)
	}
	c2, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range sets {
		got, err := c2.Get(k)
		if err != nil || got != v {
			t.Errorf("%s = %q (%v), want %q", k, got, err, v)
		}
	}
	if c2.CacheTTL() != 10*time.Second || c2.SuggestionsMax() != 3 || c2.HistoryEnabled() {
		t.Fatal("typed getters disagree with stored values")
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("perm %v", st.Mode().Perm())
	}
}

func TestValidationRejectsAndKeepsPrevious(t *testing.T) {
	c, _ := Load(filepath.Join(t.TempDir(), "c.yaml"))
	c.ModelValidator = onlyDefault
	cases := []struct{ key, val string }{
		{"cache.ttl", "-1s"},
		{"cache.ttl", "0s"},
		{"cache.ttl", "11m"},
		{"cache.ttl", "banana"},
		{"probe.timeout", "50ms"},
		{"probe.timeout", "31s"},
		{"suggestions.max", "0"},
		{"suggestions.max", "6"},
		{"suggestions.max", "x"},
		{"history.enabled", "maybe"},
		{"registry.url", "ftp://x/index.json"},
		{"registry.url", "http://example.com/index.json"},
		{"registry.url", "not a url"},
		{"registry.url", "file://relative/path"},
		{"recommender.model", "fancy"},
	}
	for _, tc := range cases {
		before, _ := c.Get(tc.key)
		err := c.Set(tc.key, tc.val)
		if err == nil {
			t.Errorf("%s=%q accepted", tc.key, tc.val)
			continue
		}
		if core.ExitCodeOf(err) != core.ExitCodeUsage {
			t.Errorf("%s=%q exit code %d, want 2", tc.key, tc.val, core.ExitCodeOf(err))
		}
		after, _ := c.Get(tc.key)
		if after != before {
			t.Errorf("%s changed from %q to %q after rejected set", tc.key, before, after)
		}
	}
	if err := c.Set("recommender.model", "fancy"); err == nil || !strings.Contains(err.Error(), "default") {
		t.Errorf("model error should list available models, got %v", err)
	}
	if err := c.Set("registry.url", "http://localhost:8080/index.json"); err != nil {
		t.Errorf("localhost http should be allowed: %v", err)
	}
}

func TestUnknownKeys(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(p, []byte("schema_version: 1\nfuture:\n  thing: 42\ncache:\n  ttl: 7s\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Set("future.thing", "1"); err == nil || core.ExitCodeOf(err) != core.ExitCodeNotFound {
		t.Fatalf("unknown key set should fail with exit 5, got %v", err)
	}
	if _, err := c.Get("nope"); err == nil {
		t.Fatal("unknown key get should fail")
	}
	if err := c.Set("cache.ttl", "8s"); err != nil {
		t.Fatal(err)
	}
	if err := c.Save(p); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "thing: 42") {
		t.Fatalf("unknown key not preserved:\n%s", b)
	}
}

func TestCorruptedFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.yaml")
	_ = os.WriteFile(p, []byte("cache: [unterminated"), 0o600)
	_, err := Load(p)
	if err == nil || !strings.Contains(err.Error(), p) {
		t.Fatalf("expected actionable error naming the file, got %v", err)
	}
	_ = os.WriteFile(p, []byte("cache:\n  ttl: -5s\n"), 0o600)
	if _, err := Load(p); err == nil {
		t.Fatal("invalid stored value should be reported")
	}
}

func TestAllSorted(t *testing.T) {
	c, _ := Load(filepath.Join(t.TempDir(), "c.yaml"))
	all := c.All()
	if len(all) != len(Keys()) {
		t.Fatalf("All() returned %d entries", len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].Key > all[i].Key {
			t.Fatal("All() not sorted")
		}
	}
	if !all[0].IsDefault {
		t.Fatal("fresh config should report defaults")
	}
}
