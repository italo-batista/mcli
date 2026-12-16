package telemetry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatingFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mcli.log")
	r := &RotatingFile{Path: p, MaxBytes: 100, Keep: 2}
	line := []byte(strings.Repeat("x", 40) + "\n")
	for i := 0; i < 10; i++ {
		if _, err := r.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	_ = r.Close()
	for _, f := range []string{p, p + ".1", p + ".2"} {
		st, err := os.Stat(f)
		if err != nil {
			t.Fatalf("missing %s", f)
		}
		if st.Size() > 100 {
			t.Fatalf("%s too large: %d", f, st.Size())
		}
	}
	if _, err := os.Stat(p + ".3"); err == nil {
		t.Fatal("kept more files than configured")
	}
}

func TestLoggerJSONAndLevel(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mcli.log")
	l, c := NewLogger(LogOptions{Path: p, Session: "s-1"})
	l.Debug("hidden")
	l.Info("hello", "component", "test")
	_ = c.Close()
	b, _ := os.ReadFile(p)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 info line, got %q", b)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &m); err != nil {
		t.Fatal(err)
	}
	if m["session"] != "s-1" || m["msg"] != "hello" {
		t.Fatalf("unexpected record %v", m)
	}
	l, c = NewLogger(LogOptions{Path: p, Debug: true})
	l.Debug("visible")
	_ = c.Close()
	b, _ = os.ReadFile(p)
	if !strings.Contains(string(b), "visible") {
		t.Fatal("debug not enabled")
	}
}
