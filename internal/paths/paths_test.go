package paths

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestResolveMCLIHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MCLI_HOME", home)
	d, err := Resolve()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"config": filepath.Join(home, "config"),
		"data":   filepath.Join(home, "data"),
		"state":  filepath.Join(home, "state"),
		"cache":  filepath.Join(home, "cache"),
	}
	got := map[string]string{"config": d.Config, "data": d.Data, "state": d.State, "cache": d.Cache}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestResolveXDG(t *testing.T) {
	t.Setenv("MCLI_HOME", "")
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "c"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "d"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "s"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(base, "k"))
	d, err := Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if d.Config != filepath.Join(base, "c", "mcli") || d.Data != filepath.Join(base, "d", "mcli") ||
		d.State != filepath.Join(base, "s", "mcli") || d.Cache != filepath.Join(base, "k", "mcli") {
		t.Fatalf("unexpected dirs %+v", d)
	}
}

func TestResolveDefaultsToHome(t *testing.T) {
	t.Setenv("MCLI_HOME", "")
	for _, k := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(k, "")
	}
	h := t.TempDir()
	t.Setenv("HOME", h)
	d, err := Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if d.Config != filepath.Join(h, ".config", "mcli") || d.Data != filepath.Join(h, ".local", "share", "mcli") {
		t.Fatalf("unexpected dirs %+v", d)
	}
}

func TestEnsurePermissions(t *testing.T) {
	t.Setenv("MCLI_HOME", t.TempDir())
	d, _ := Resolve()
	if err := d.Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{d.Config, d.Data, d.State, d.Cache} {
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o700 {
			t.Errorf("%s perm %v, want 0700", p, st.Mode().Perm())
		}
	}
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", "f.json")
	if err := WriteFileAtomic(p, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(p, []byte("two")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if string(b) != "two" {
		t.Fatalf("content %q", b)
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("perm %v, want 0600", st.Mode().Perm())
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 1 {
		t.Fatalf("temp files left behind: %v", entries)
	}
}

func TestLockSerializes(t *testing.T) {
	dir := t.TempDir()
	var mu sync.Mutex
	inside := 0
	maxInside := 0
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l, err := Lock(dir)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			inside++
			if inside > maxInside {
				maxInside = inside
			}
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
			mu.Lock()
			inside--
			mu.Unlock()
			if err := l.Unlock(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if maxInside != 1 {
		t.Fatalf("lock allowed %d holders", maxInside)
	}
}
