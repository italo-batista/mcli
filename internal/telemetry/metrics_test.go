package telemetry

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestRecordAndSnapshot(t *testing.T) {
	r := NewRegistry()
	r.Record("registry", "fetch_index", "https", "ok", 20*time.Millisecond)
	r.Record("registry", "fetch_index", "https", "error", 3*time.Second)
	s := r.Snapshot()
	if len(s.Counters) != 2 || len(s.Histograms) != 1 {
		t.Fatalf("snapshot %+v", s)
	}
	h := s.Histograms[0]
	if h.Count != 2 || h.Quantile(0.5) != 25 {
		t.Fatalf("histogram %+v q50=%v", h, h.Quantile(0.5))
	}
}

func TestMergeIntoConcurrent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "metrics.json")
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := NewRegistry()
			for j := 0; j < 10; j++ {
				r.Record("entities", "probe", "docker", "ok", time.Millisecond)
			}
			if err := r.MergeInto(p); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	s, err := LoadSnapshot(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Counters) != 1 || s.Counters[0].Value != 50 || s.Histograms[0].Count != 50 {
		t.Fatalf("lost updates: %+v", s)
	}
}
