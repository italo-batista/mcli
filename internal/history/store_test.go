package history

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAppendSanitizesAndReads(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "history.jsonl"), 100)
	err := s.Append(Record{TS: time.Now(), Session: "s1", Line: "docker login -p hunter2 r.io", Plugin: "docker", Signature: "docker login", ExitClass: "ok", DurationMS: 5})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(s.path)
	if strings.Contains(string(b), "hunter2") {
		t.Fatal("secret persisted")
	}
	recs, err := s.ReadAll()
	if err != nil || len(recs) != 1 || recs[0].Signature != "docker login" {
		t.Fatalf("recs=%v err=%v", recs, err)
	}
	st, _ := os.Stat(s.path)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("perm %v", st.Mode().Perm())
	}
}

func TestConcurrentAppendersAndCap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	const writers, each, capLines = 4, 60, 100
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			s := NewStore(path, capLines) // separate stores emulate separate sessions
			for i := 0; i < each; i++ {
				if err := s.Append(Record{Line: fmt.Sprintf("docker ps #%d-%d", w, i), Signature: "docker ps"}); err != nil {
					t.Error(err)
				}
			}
		}(w)
	}
	wg.Wait()
	recs, err := NewStore(path, capLines).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) > capLines+capLines/10 || len(recs) < capLines/2 {
		t.Fatalf("expected about %d records after compaction, got %d", capLines, len(recs))
	}
	for _, r := range recs {
		if r.Signature != "docker ps" {
			t.Fatalf("corrupted record %+v", r)
		}
	}
}

func TestClear(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "h.jsonl"), 10)
	_ = s.Append(Record{Line: "docker ps"})
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	recs, _ := s.ReadAll()
	if len(recs) != 0 {
		t.Fatalf("not cleared: %v", recs)
	}
}

func TestReadAllSkipsCorruptLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "h.jsonl")
	_ = os.WriteFile(p, []byte("{\"line\":\"a\"}\nnot json\n{\"line\":\"b\"}\n"), 0o600)
	recs, err := NewStore(p, 10).ReadAll()
	if err != nil || len(recs) != 2 {
		t.Fatalf("recs=%v err=%v", recs, err)
	}
}
