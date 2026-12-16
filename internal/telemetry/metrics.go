package telemetry

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/italo-batista/mcli/internal/paths"
)

// BucketsMS are the fixed latency histogram upper bounds in milliseconds (last is +Inf).
var BucketsMS = []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000}

// Labels identify a metric series. Values MUST be bounded (no user data).
type Labels struct {
	Component string `json:"component"`
	Operation string `json:"operation"`
	Provider  string `json:"provider,omitempty"`
	Status    string `json:"status,omitempty"`
}

// Counter is a persisted counter value.
type Counter struct {
	Labels
	Value float64 `json:"value"`
}

// Histogram is a persisted latency histogram. Counts has len(BucketsMS)+1 entries.
type Histogram struct {
	Labels
	BucketsMS []float64 `json:"buckets_ms"`
	Counts    []uint64  `json:"counts"`
	SumMS     float64   `json:"sum_ms"`
	Count     uint64    `json:"count"`
}

// Snapshot is the metrics.json document.
type Snapshot struct {
	Counters   []Counter   `json:"counters"`
	Histograms []Histogram `json:"histograms"`
	UpdatedAt  time.Time   `json:"updated_at"`
}

// Registry accumulates metrics in memory.
type Registry struct {
	mu       sync.Mutex
	counters map[Labels]float64
	hists    map[Labels]*Histogram
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{counters: map[Labels]float64{}, hists: map[Labels]*Histogram{}}
}

// Default is the process-wide registry.
var Default = NewRegistry()

// Inc adds 1 to the counter identified by l.
func (r *Registry) Inc(l Labels) { r.Add(l, 1) }

// Add adds v to the counter identified by l.
func (r *Registry) Add(l Labels, v float64) {
	r.mu.Lock()
	r.counters[l] += v
	r.mu.Unlock()
}

// Observe records a latency for l (Status is ignored for histograms).
func (r *Registry) Observe(l Labels, d time.Duration) {
	l.Status = ""
	ms := float64(d) / float64(time.Millisecond)
	r.mu.Lock()
	defer r.mu.Unlock()
	h, ok := r.hists[l]
	if !ok {
		h = &Histogram{Labels: l, BucketsMS: BucketsMS, Counts: make([]uint64, len(BucketsMS)+1)}
		r.hists[l] = h
	}
	i := sort.SearchFloat64s(BucketsMS, ms)
	h.Counts[i]++
	h.SumMS += ms
	h.Count++
}

// Record is a helper that increments the call counter with status and observes latency.
func (r *Registry) Record(component, operation, provider, status string, d time.Duration) {
	l := Labels{Component: component, Operation: operation, Provider: provider, Status: status}
	r.Inc(l)
	r.Observe(l, d)
}

// Snapshot returns a sorted copy of the current values.
func (r *Registry) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := Snapshot{UpdatedAt: time.Now().UTC()}
	for l, v := range r.counters {
		s.Counters = append(s.Counters, Counter{Labels: l, Value: v})
	}
	for _, h := range r.hists {
		c := *h
		c.Counts = append([]uint64(nil), h.Counts...)
		s.Histograms = append(s.Histograms, c)
	}
	sortSnapshot(&s)
	return s
}

// Reset clears all values (used after a successful merge).
func (r *Registry) Reset() {
	r.mu.Lock()
	r.counters = map[Labels]float64{}
	r.hists = map[Labels]*Histogram{}
	r.mu.Unlock()
}

// MergeInto adds the registry's values to the snapshot stored at path (under lock)
// and resets the registry, so concurrent processes never lose counts.
func (r *Registry) MergeInto(path string) error {
	delta := r.Snapshot()
	l, err := paths.Lock(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = l.Unlock() }()
	cur, err := LoadSnapshot(path)
	if err != nil {
		cur = Snapshot{} // corrupted file: start over rather than fail
	}
	merged := Merge(cur, delta)
	b, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return err
	}
	if err := paths.WriteFileAtomic(path, b); err != nil {
		return err
	}
	r.Reset()
	return nil
}

// LoadSnapshot reads metrics.json; a missing file yields an empty snapshot.
func LoadSnapshot(path string) (Snapshot, error) {
	var s Snapshot
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(b, &s)
	return s, err
}

// Merge returns a + b.
func Merge(a, b Snapshot) Snapshot {
	counters := map[Labels]float64{}
	for _, c := range append(a.Counters, b.Counters...) {
		counters[c.Labels] += c.Value
	}
	hists := map[Labels]*Histogram{}
	for _, h := range append(a.Histograms, b.Histograms...) {
		cur, ok := hists[h.Labels]
		if !ok {
			cp := h
			cp.Counts = make([]uint64, len(BucketsMS)+1)
			cp.BucketsMS = BucketsMS
			cp.SumMS, cp.Count = 0, 0
			cur = &cp
			hists[h.Labels] = cur
		}
		for i := 0; i < len(cur.Counts) && i < len(h.Counts); i++ {
			cur.Counts[i] += h.Counts[i]
		}
		cur.SumMS += h.SumMS
		cur.Count += h.Count
	}
	out := Snapshot{UpdatedAt: time.Now().UTC()}
	for l, v := range counters {
		out.Counters = append(out.Counters, Counter{Labels: l, Value: v})
	}
	for _, h := range hists {
		out.Histograms = append(out.Histograms, *h)
	}
	sortSnapshot(&out)
	return out
}

// Quantile estimates the q-quantile (0..1) in milliseconds from bucket bounds.
func (h Histogram) Quantile(q float64) float64 {
	if h.Count == 0 {
		return 0
	}
	target := uint64(q*float64(h.Count) + 0.5)
	var acc uint64
	for i, c := range h.Counts {
		acc += c
		if acc >= target {
			if i < len(h.BucketsMS) {
				return h.BucketsMS[i]
			}
			break
		}
	}
	return h.BucketsMS[len(h.BucketsMS)-1]
}

func key(l Labels) string { return l.Component + "/" + l.Operation + "/" + l.Provider + "/" + l.Status }

func sortSnapshot(s *Snapshot) {
	sort.Slice(s.Counters, func(i, j int) bool { return key(s.Counters[i].Labels) < key(s.Counters[j].Labels) })
	sort.Slice(s.Histograms, func(i, j int) bool { return key(s.Histograms[i].Labels) < key(s.Histograms[j].Labels) })
}
