package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/core"
)

func TestReloaderDetectsChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "installed.json")
	loads := 0
	r := &Reloader{Path: path, Load: func() []core.CLIPlugin { loads++; return nil }}
	r.Prime() // file missing
	if _, ok := r.Check(); ok {
		t.Fatal("reload without change")
	}
	if err := os.WriteFile(path, []byte(`{"plugins":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Check(); !ok || loads != 1 {
		t.Fatalf("creation not detected (loads %d)", loads)
	}
	if _, ok := r.Check(); ok {
		t.Fatal("second check reloaded again")
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Check(); !ok || loads != 2 {
		t.Fatal("mtime change not detected")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Check(); !ok {
		t.Fatal("removal not detected")
	}
}

func TestModelReloadsPlugins(t *testing.T) {
	m, _, s := newTestModel(t, "docker")
	kube := testPlugins(t, "kubectl")
	path := filepath.Join(t.TempDir(), "installed.json")
	m.WithReloader(&Reloader{Path: path, Load: func() []core.CLIPlugin { return append(testPlugins(t, "docker"), kube...) }})
	for _, sg := range m.Next() {
		if strings.HasPrefix(sg.Text, "kubectl") {
			t.Fatal("kubectl suggested before install")
		}
	}
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil { // another terminal ran add plugin
		t.Fatal(err)
	}
	msg := m.checkReload()()
	rm, ok := msg.(reloadedMsg)
	if !ok {
		t.Fatalf("msg %T", msg)
	}
	_, cmd := m.Update(rm)
	drain(t, m, cmd)
	if len(s.ActivePlugins()) != 2 {
		t.Fatalf("plugins %d", len(s.ActivePlugins()))
	}
	typeText(t, m, "kub")
	if m.ghost() != "ectl" {
		t.Fatalf("kubectl not completable after reload: ghost %q", m.ghost())
	}
}
