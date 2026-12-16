package registry_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/registry"
	"github.com/italo-batista/mcli/internal/telemetry"
	"github.com/italo-batista/mcli/internal/testutil"
)

func installFrom(t *testing.T, f *fakeRegistry, c *registry.Client, s *registry.Store, name string) error {
	t.Helper()
	ix, err := c.FetchIndex(context.Background())
	if err != nil {
		return err
	}
	_, v, err := ix.Select(name, "")
	if err != nil {
		return err
	}
	b, err := c.Download(context.Background(), v)
	if err != nil {
		return err
	}
	_, err = s.Install(b, v.SHA256, &registry.Expect{Name: name, Version: v.Version, PluginAPIVersion: v.PluginAPIVersion}, "registry")
	return err
}

func TestInstallAndLoad(t *testing.T) {
	dirs := testutil.Home(t)
	f := newFakeRegistry(t)
	f.add("docker", "1.0.0", 1, pkgBytes(t, "docker"), "")
	c := registry.NewClient(f.url(), dirs)
	s := registry.NewStore(dirs)
	if err := installFrom(t, f, c, s, "docker"); err != nil {
		t.Fatal(err)
	}
	st, _ := s.ReadState()
	e, ok := st.Find("docker")
	if !ok || !e.Active || e.Source != "registry" || e.Version != "1.0.0" {
		t.Fatalf("state %+v", st)
	}
	plugins, errs := s.LoadActive(testutil.NewFakeRunner())
	if len(errs) != 0 || len(plugins) != 1 || plugins[0].Name() != "docker" {
		t.Fatalf("loaded %v errs %v", plugins, errs)
	}
	fi, _ := os.Stat(filepath.Join(dirs.Plugins(), e.File))
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("package perm %v", fi.Mode().Perm())
	}
}

func TestChecksumMismatchLeavesStateIntact(t *testing.T) {
	dirs := testutil.Home(t)
	f := newFakeRegistry(t)
	good := pkgBytes(t, "kubectl")
	f.add("kubectl", "1.0.0", 1, good, "")
	c := registry.NewClient(f.url(), dirs)
	s := registry.NewStore(dirs)
	s.Metrics = telemetry.NewRegistry()
	if err := installFrom(t, f, c, s, "kubectl"); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(dirs.InstalledFile())
	// Publish a tampered 1.1.0: bytes changed after the checksum was computed.
	tampered := []byte(strings.Replace(string(good), `"version": "1.0.0"`, `"version": "1.1.0"`, 1))
	f.add("kubectl", "1.1.0", 1, append(tampered, ' '), registry.SHA256Hex(tampered))
	err := installFrom(t, f, c, s, "kubectl")
	if core.ExitCodeOf(err) != core.ExitCodeVerification || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("got %v", err)
	}
	after, _ := os.ReadFile(dirs.InstalledFile())
	if string(before) != string(after) {
		t.Fatal("installed.json changed after a failed install")
	}
	entries, _ := os.ReadDir(dirs.Plugins())
	if len(entries) != 1 {
		t.Fatalf("partial files left: %v", entries)
	}
}

func TestIndexPackageMismatchRejected(t *testing.T) {
	dirs := testutil.Home(t)
	f := newFakeRegistry(t)
	f.add("kubectl", "9.9.9", 1, pkgBytes(t, "kubectl"), "") // package says 1.0.0
	s := registry.NewStore(dirs)
	s.Metrics = telemetry.NewRegistry()
	err := installFrom(t, f, registry.NewClient(f.url(), dirs), s, "kubectl")
	if core.ExitCodeOf(err) != core.ExitCodeVerification || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("got %v", err)
	}
	found := false
	for _, ctr := range s.Metrics.Snapshot().Counters {
		if ctr.Labels.Operation == "install" && ctr.Labels.Status == "verification_failed" {
			found = true
		}
	}
	if !found {
		t.Fatal("failure counter not incremented")
	}
}

func TestIncompatiblePackage(t *testing.T) {
	dirs := testutil.Home(t)
	var m map[string]any
	_ = json.Unmarshal(pkgBytes(t, "docker"), &m)
	m["plugin_api_version"] = 2
	b, _ := json.Marshal(m)
	_, err := registry.NewStore(dirs).Install(b, registry.SHA256Hex(b), nil, "file")
	if core.ExitCodeOf(err) != core.ExitCodeVerification || !strings.Contains(err.Error(), "upgrade mcli") {
		t.Fatalf("got %v", err)
	}
}

func TestCrashBeforeStateSwitchKeepsOldPlugin(t *testing.T) {
	dirs := testutil.Home(t)
	s := registry.NewStore(dirs)
	b := pkgBytes(t, "docker")
	if _, err := s.Install(b, registry.SHA256Hex(b), nil, "file"); err != nil {
		t.Fatal(err)
	}
	// Simulate a crash after writing a new package file but before installed.json switched.
	_ = os.WriteFile(filepath.Join(dirs.Plugins(), "docker@2.0.0-deadbeef0000.json"), []byte("garbage"), 0o600)
	plugins, errs := s.LoadActive(testutil.NewFakeRunner())
	if len(errs) != 0 || len(plugins) != 1 || plugins[0].Version() != "1.0.0" {
		t.Fatalf("old plugin not usable: %v %v", plugins, errs)
	}
}

func TestDamagedPackageReported(t *testing.T) {
	dirs := testutil.Home(t)
	s := registry.NewStore(dirs)
	b := pkgBytes(t, "docker")
	_, _ = s.Install(b, registry.SHA256Hex(b), nil, "file")
	st, _ := s.ReadState()
	e, _ := st.Find("docker")
	_ = os.WriteFile(filepath.Join(dirs.Plugins(), e.File), []byte("{}"), 0o600)
	plugins, errs := s.LoadActive(testutil.NewFakeRunner())
	if len(plugins) != 0 || len(errs) != 1 || !strings.Contains(errs[0].Error(), "mcli add plugin docker") {
		t.Fatalf("plugins %v errs %v", plugins, errs)
	}
}

func TestConcurrentInstallsSerialized(t *testing.T) {
	dirs := testutil.Home(t)
	s := registry.NewStore(dirs)
	var wg sync.WaitGroup
	for _, n := range []string{"docker", "kubectl", "docker", "kubectl"} {
		wg.Add(1)
		go func(n string) {
			defer wg.Done()
			b := pkgBytes(t, n)
			if _, err := s.Install(b, registry.SHA256Hex(b), nil, "file"); err != nil {
				t.Error(err)
			}
		}(n)
	}
	wg.Wait()
	st, _ := s.ReadState()
	if len(st.Plugins) != 2 {
		t.Fatalf("state %+v", st)
	}
	plugins, errs := s.LoadActive(testutil.NewFakeRunner())
	if len(plugins) != 2 || len(errs) != 0 {
		t.Fatalf("plugins %v errs %v", plugins, errs)
	}
}

func TestRemove(t *testing.T) {
	dirs := testutil.Home(t)
	s := registry.NewStore(dirs)
	b := pkgBytes(t, "docker")
	_, _ = s.Install(b, registry.SHA256Hex(b), nil, "file")
	if err := s.Remove("docker"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("docker"); core.ExitCodeOf(err) != core.ExitCodeNotFound {
		t.Fatalf("second remove: %v", err)
	}
	entries, _ := os.ReadDir(dirs.Plugins())
	if len(entries) != 0 {
		t.Fatalf("files left: %v", entries)
	}
}
