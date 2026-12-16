package defaultmodel_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/recommender"
	"github.com/italo-batista/mcli/internal/recommender/defaultmodel"
	"github.com/italo-batista/mcli/internal/telemetry"
	"github.com/italo-batista/mcli/internal/testutil"
)

func modelAt(t *testing.T, path string) *defaultmodel.Model {
	t.Helper()
	m, err := defaultmodel.New(recommender.Deps{ProfilePath: path, Metrics: telemetry.NewRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func ev(prev, sig string) core.CommandEvent {
	return core.CommandEvent{Plugin: "docker", PrevSignature: prev, PrevExitClass: core.ExitOK, Signature: sig, ExitClass: core.ExitOK}
}

func dockerSession(t *testing.T) *testutil.FakeSession {
	d := load(t, "docker")
	s := &testutil.FakeSession{Plugins: []core.CLIPlugin{d}}
	s.AddEntities("docker", core.Entity{Kind: "container", Name: "api"}, core.Entity{Kind: "image", Name: "nginx"})
	s.LastCmd = executed(d, "docker ps", 0, "")
	return s
}

func TestObserveAndFlushPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.json")
	m := modelAt(t, path)
	m.Observe(ev("docker ps", "docker stats"))
	m.Observe(core.CommandEvent{Plugin: "docker", Signature: "docker logs",
		EntityRefs: []core.EntityRef{{Kind: "container", Name: "api"}}, At: time.Unix(1_700_000_000, 0)})
	if err := m.Flush(); err != nil {
		t.Fatal(err)
	}
	p, err := defaultmodel.LoadProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Unigrams["docker stats"] != 1 || p.Transitions["docker ps|ok"]["docker stats"] != 1 ||
		p.EntityRecency["docker/container/api"] != 1_700_000_000 || p.Model != "default" {
		t.Fatalf("profile %+v", p)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
	// Flushing twice does not double-count.
	if err := m.Flush(); err != nil {
		t.Fatal(err)
	}
	p, _ = defaultmodel.LoadProfile(path)
	if p.Unigrams["docker stats"] != 1 {
		t.Fatalf("double counted: %v", p.Unigrams)
	}
	// A new model instance starts from the persisted profile.
	if p2 := modelAt(t, path); p2.Warning() != nil {
		t.Fatal(p2.Warning())
	}
}

func TestDockerStatsOvertakesAfterFiveRepetitions(t *testing.T) {
	s := dockerSession(t)
	m := modelAt(t, filepath.Join(t.TempDir(), "profile.json"))
	sig := func() string { return m.Next(context.Background(), s, 3)[0].Signature }
	if sig() == "docker stats" {
		t.Fatal("stats already on top before personalization")
	}
	for i := 0; i < 5; i++ {
		m.Observe(ev("docker ps", "docker stats"))
	}
	if got := sig(); got != "docker stats" {
		t.Fatalf("top after 5 repetitions: %s", got)
	}
}

func TestConcurrentFlushesMergeWithoutLoss(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.json")
	const sessions, events = 6, 40
	var wg sync.WaitGroup
	for i := 0; i < sessions; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := modelAt(t, path)
			for j := 0; j < events; j++ {
				m.Observe(ev("docker ps", "docker logs"))
				if j%10 == 9 {
					if err := m.Flush(); err != nil {
						t.Error(err)
					}
				}
			}
		}()
	}
	wg.Wait()
	p, err := defaultmodel.LoadProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Transitions["docker ps|ok"]["docker logs"]; got != sessions*events {
		t.Fatalf("merged count %v, want %d", got, sessions*events)
	}
}

func TestRecencyCap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.json")
	m := modelAt(t, path)
	base := time.Unix(1_700_000_000, 0)
	for i := 0; i < defaultmodel.MaxRecency+300; i++ {
		m.Observe(core.CommandEvent{Plugin: "docker", Signature: "docker logs", At: base.Add(time.Duration(i) * time.Second),
			EntityRefs: []core.EntityRef{{Kind: "container", Name: fmt.Sprintf("c%04d", i)}}})
	}
	if err := m.Flush(); err != nil {
		t.Fatal(err)
	}
	p, _ := defaultmodel.LoadProfile(path)
	if len(p.EntityRecency) != defaultmodel.MaxRecency {
		t.Fatalf("recency entries %d", len(p.EntityRecency))
	}
	if _, ok := p.EntityRecency["docker/container/c0000"]; ok {
		t.Fatal("oldest entry kept")
	}
	if _, ok := p.EntityRecency[fmt.Sprintf("docker/container/c%04d", defaultmodel.MaxRecency+299)]; !ok {
		t.Fatal("newest entry dropped")
	}
}

func TestCorruptProfileResetsWithWarning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := modelAt(t, path)
	if w := m.Warning(); w == nil || !errors.Is(w, defaultmodel.ErrCorruptProfile) || !strings.Contains(w.Error(), path) {
		t.Fatalf("warning %v", w)
	}
	if _, err := os.Stat(path + ".corrupt"); err != nil {
		t.Fatal("corrupt file not preserved")
	}
	m.Observe(ev("docker ps", "docker logs"))
	if err := m.Flush(); err != nil {
		t.Fatal(err)
	}
	if p, err := defaultmodel.LoadProfile(path); err != nil || p.Unigrams["docker logs"] != 1 {
		t.Fatalf("fresh profile %v %v", p, err)
	}
}

func TestClearProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.json")
	m := modelAt(t, path)
	m.Observe(ev("docker ps", "docker logs"))
	_ = m.Flush()
	if err := defaultmodel.ClearProfile(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("profile not removed")
	}
	if err := defaultmodel.ClearProfile(path); err != nil {
		t.Fatal("clearing twice must succeed")
	}
}

func TestFlushWithoutPathIsNoop(t *testing.T) {
	m := newModel(t)
	m.Observe(ev("docker ps", "docker logs"))
	if err := m.Flush(); err != nil {
		t.Fatal(err)
	}
}
