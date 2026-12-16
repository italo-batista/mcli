package registry_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/registry"
	"github.com/italo-batista/mcli/internal/telemetry"
	"github.com/italo-batista/mcli/internal/testutil"
)

// fakeRegistry serves an index plus packages from memory.
type fakeRegistry struct {
	srv      *httptest.Server
	packages map[string][]byte
	index    registry.Index
	hits     atomic.Int64
	delay    time.Duration
}

func newFakeRegistry(t *testing.T) *fakeRegistry {
	t.Helper()
	f := &fakeRegistry{packages: map[string][]byte{}, index: registry.Index{SchemaVersion: 1, GeneratedAt: time.Now().UTC()}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		if f.delay > 0 {
			time.Sleep(f.delay)
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "index.json" {
			_ = json.NewEncoder(w).Encode(f.index)
			return
		}
		b, ok := f.packages[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// add publishes b as name@version with its real checksum (or a forged one).
func (f *fakeRegistry) add(name, version string, api int, b []byte, forgedSHA string) {
	file := fmt.Sprintf("%s-%s.json", name, version)
	f.packages[file] = b
	sha := registry.SHA256Hex(b)
	if forgedSHA != "" {
		sha = forgedSHA
	}
	v := registry.IndexVersion{Version: version, PluginAPIVersion: api, URL: file, SHA256: sha, Size: int64(len(b))}
	for i := range f.index.Plugins {
		if f.index.Plugins[i].Name == name {
			f.index.Plugins[i].Versions = append(f.index.Plugins[i].Versions, v)
			return
		}
	}
	f.index.Plugins = append(f.index.Plugins, registry.IndexPlugin{Name: name, Description: name + " assistance", Versions: []registry.IndexVersion{v}})
}

func (f *fakeRegistry) url() string { return f.srv.URL + "/index.json" }

func pkgBytes(t *testing.T, name string) []byte {
	return testutil.ReadFile(t, "internal/plugin/testdata/"+name+".json")
}

func TestFetchIndexAndCache(t *testing.T) {
	dirs := testutil.Home(t)
	f := newFakeRegistry(t)
	f.add("docker", "1.0.0", 1, pkgBytes(t, "docker"), "")
	c := registry.NewClient(f.url(), dirs)
	c.Metrics = telemetry.NewRegistry()
	ix, err := c.FetchIndex(context.Background())
	if err != nil || len(ix.Plugins) != 1 {
		t.Fatalf("ix=%v err=%v", ix, err)
	}
	cached, at, err := c.CachedIndex()
	if err != nil || len(cached.Plugins) != 1 || at.IsZero() {
		t.Fatalf("cache %v %v %v", cached, at, err)
	}
	snap := c.Metrics.Snapshot()
	if len(snap.Counters) == 0 || snap.Counters[0].Labels.Operation != "fetch_index" {
		t.Fatalf("telemetry not recorded: %+v", snap)
	}
}

func TestFetchIndexOffline(t *testing.T) {
	dirs := testutil.Home(t)
	c := registry.NewClient("http://127.0.0.1:9/index.json", dirs)
	c.HTTP.Timeout = 500 * time.Millisecond
	_, err := c.FetchIndex(context.Background())
	if core.ExitCodeOf(err) != core.ExitCodeNetwork || !strings.Contains(err.Error(), "--file") {
		t.Fatalf("got %v", err)
	}
}

func TestFetchIndexTimeout(t *testing.T) {
	dirs := testutil.Home(t)
	f := newFakeRegistry(t)
	f.delay = 300 * time.Millisecond
	c := registry.NewClient(f.url(), dirs)
	c.HTTP.Timeout = 50 * time.Millisecond
	if _, err := c.FetchIndex(context.Background()); core.ExitCodeOf(err) != core.ExitCodeNetwork {
		t.Fatalf("got %v", err)
	}
}

func TestHTTPSEnforcement(t *testing.T) {
	dirs := testutil.Home(t)
	c := registry.NewClient("http://example.com/index.json", dirs)
	if _, err := c.FetchIndex(context.Background()); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("insecure http accepted: %v", err)
	}
	c = registry.NewClient("https://example.com/reg/index.json", dirs)
	if _, err := c.ResolveURL("http://evil.example/p.json"); err == nil {
		t.Fatal("insecure package URL accepted")
	}
	if _, err := c.ResolveURL("file:///etc/passwd"); err == nil {
		t.Fatal("remote index referencing local file accepted")
	}
	u, err := c.ResolveURL("docker-1.0.0.json")
	if err != nil || u != "https://example.com/reg/docker-1.0.0.json" {
		t.Fatalf("relative resolution %q %v", u, err)
	}
}

func TestFileIndex(t *testing.T) {
	dirs := testutil.Home(t)
	dir := t.TempDir()
	b := pkgBytes(t, "docker")
	_ = os.WriteFile(filepath.Join(dir, "docker-1.0.0.json"), b, 0o600)
	ix := registry.Index{SchemaVersion: 1, Plugins: []registry.IndexPlugin{{Name: "docker", Versions: []registry.IndexVersion{
		{Version: "1.0.0", PluginAPIVersion: 1, URL: "docker-1.0.0.json", SHA256: registry.SHA256Hex(b), Size: int64(len(b))}}}}}
	ib, _ := json.Marshal(ix)
	_ = os.WriteFile(filepath.Join(dir, "index.json"), ib, 0o600)
	c := registry.NewClient(registry.FileURL(filepath.Join(dir, "index.json")), dirs)
	got, err := c.FetchIndex(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, v, _ := got.Select("docker", "")
	if _, err := c.Download(context.Background(), v); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeIndexRejects(t *testing.T) {
	bad := []string{
		`{"schema_version": 2, "plugins": []}`,
		`{"schema_version": 1, "plugins": [{"name": "x", "versions": [{"version": "nope", "plugin_api_version": 1, "url": "u", "sha256": "` + strings.Repeat("a", 64) + `"}]}]}`,
		`{"schema_version": 1, "plugins": [{"name": "x", "versions": [{"version": "1.0.0", "plugin_api_version": 1, "url": "u", "sha256": "abc"}]}]}`,
		`{"schema_version": 1, "plugins": [], "extra": true}`,
		`not json`,
	}
	for _, b := range bad {
		if _, err := registry.DecodeIndex([]byte(b)); err == nil {
			t.Errorf("accepted %s", b)
		}
	}
}

func TestSelectVersion(t *testing.T) {
	sha := strings.Repeat("a", 64)
	ix := &registry.Index{SchemaVersion: 1, Plugins: []registry.IndexPlugin{{Name: "kubectl", Versions: []registry.IndexVersion{
		{Version: "1.0.0", PluginAPIVersion: 1, URL: "a", SHA256: sha},
		{Version: "1.2.0", PluginAPIVersion: 1, URL: "b", SHA256: sha},
		{Version: "1.3.0-rc.1", PluginAPIVersion: 1, URL: "c", SHA256: sha},
		{Version: "2.0.0", PluginAPIVersion: 2, URL: "d", SHA256: sha},
	}}}}
	_, v, err := ix.Select("kubectl", "")
	if err != nil || v.Version != "1.2.0" {
		t.Fatalf("selected %v %v", v, err)
	}
	if _, v, err = ix.Select("kubectl", "1.0.0"); err != nil || v.URL != "a" {
		t.Fatalf("pinned %v %v", v, err)
	}
	if _, _, err = ix.Select("kubectl", "2.0.0"); core.ExitCodeOf(err) != core.ExitCodeVerification {
		t.Fatalf("incompatible pinned version: %v", err)
	}
	if _, _, err = ix.Select("kubctl", ""); core.ExitCodeOf(err) != core.ExitCodeNotFound || !strings.Contains(err.Error(), "kubectl") {
		t.Fatalf("unknown name: %v", err)
	}
	only2 := &registry.Index{SchemaVersion: 1, Plugins: []registry.IndexPlugin{{Name: "x", Versions: []registry.IndexVersion{{Version: "2.0.0", PluginAPIVersion: 2, URL: "d", SHA256: sha}}}}}
	if _, _, err = only2.Select("x", ""); core.ExitCodeOf(err) != core.ExitCodeVerification {
		t.Fatalf("no compatible version: %v", err)
	}
}
