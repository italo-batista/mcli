package defaultmodel_test

import (
	"context"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/testutil"
)

func completeSession(t testing.TB) *testutil.FakeSession {
	k, d := load(t, "kubectl"), load(t, "docker")
	s := &testutil.FakeSession{Plugins: []core.CLIPlugin{k, d}, Scopes: map[string]string{"kubectl": "shop"}}
	s.AddEntities("kubectl",
		pod("api-7f9c6d5b4-x2k8p", "shop", "CrashLoopBackOff", true),
		pod("web-1", "shop", "Running", false),
		pod("worker-2", "shop", "ImagePullBackOff", true),
		pod("other", "default", "Running", false),
		core.Entity{Kind: "namespace", Name: "default"},
		core.Entity{Kind: "namespace", Name: "shop"},
		core.Entity{Kind: "namespace", Name: "kube-system"},
	)
	s.AddEntities("docker",
		core.Entity{Kind: "container", Name: "api", State: "running"},
		core.Entity{Kind: "image", Name: "nginx:1.27"},
	)
	return s
}

func complete(t testing.TB, s core.SessionView, line string, limit int) []core.Suggestion {
	m := newModelTB(t)
	return m.Complete(context.Background(), core.CompletionRequest{Line: line, Cursor: len(line), Session: s}, limit)
}

func values(sg []core.Suggestion) []string {
	out := make([]string, len(sg))
	for i, s := range sg {
		out[i] = s.Text
	}
	return out
}

func TestCompleteSubcommand(t *testing.T) {
	got := complete(t, completeSession(t), "kubectl ge", 5)
	if len(got) == 0 || got[0].Text != "get" || got[0].Replace != [2]int{8, 10} || got[0].Kind != core.SuggestCompletion {
		t.Fatalf("got %+v", got)
	}
	// Empty partial after the binary lists subcommands ranked by the prior: get first.
	got = complete(t, completeSession(t), "kubectl ", 5)
	if len(got) == 0 || got[0].Text != "get" || got[0].Replace != [2]int{8, 8} {
		t.Fatalf("got %v", values(got))
	}
}

func TestCompleteCommandName(t *testing.T) {
	got := complete(t, completeSession(t), "kub", 5)
	if len(got) != 1 || got[0].Text != "kubectl" {
		t.Fatalf("got %v", values(got))
	}
	if got := complete(t, completeSession(t), "helm ", 5); len(got) != 0 {
		t.Fatalf("unknown tool completed: %v", values(got))
	}
	if got := complete(t, completeSession(t), "kubectl get pods | gr", 5); len(got) != 0 {
		t.Fatalf("completion inside a pipeline: %v", values(got))
	}
}

func TestCompleteEntitiesFromCache(t *testing.T) {
	got := values(complete(t, completeSession(t), "kubectl logs w", 5))
	sort.Strings(got)
	if strings.Join(got, ",") != "web-1,worker-2" {
		t.Fatalf("got %v", got)
	}
	// Explicit namespace scopes the lookup.
	got = values(complete(t, completeSession(t), "kubectl logs -n default o", 5))
	if len(got) != 1 || got[0] != "other" {
		t.Fatalf("got %v", got)
	}
	// Reason carries the entity state.
	sg := complete(t, completeSession(t), "kubectl logs wo", 5)
	if len(sg) != 1 || !strings.Contains(sg[0].Reason, "ImagePullBackOff") {
		t.Fatalf("got %+v", sg)
	}
}

func TestCompleteFlagsWithDescriptions(t *testing.T) {
	got := complete(t, completeSession(t), "docker run --", 10)
	vals := values(got)
	if len(got) < 3 || vals[0] != "--detach" {
		t.Fatalf("got %v", vals)
	}
	for _, g := range got {
		if g.Reason == "" {
			t.Fatalf("flag without description: %+v", g)
		}
	}
}

func TestCompleteNamespaceFlagValue(t *testing.T) {
	got := values(complete(t, completeSession(t), "kubectl get pods -n ", 5))
	sort.Strings(got)
	if strings.Join(got, ",") != "default,kube-system,shop" {
		t.Fatalf("got %v", got)
	}
	got = values(complete(t, completeSession(t), "kubectl get pods -n s", 5))
	if len(got) != 1 || got[0] != "shop" {
		t.Fatalf("got %v", got)
	}
}

func TestCompleteDaemonDownStillCompletesCatalog(t *testing.T) {
	s := completeSession(t)
	s.Ents = nil // daemon down: no entities cached
	start := time.Now()
	got := values(complete(t, s, "docker lo", 5))
	if len(got) != 1 || got[0] != "logs" || time.Since(start) > 50*time.Millisecond {
		t.Fatalf("got %v in %v", got, time.Since(start))
	}
	if got := complete(t, s, "docker logs ", 5); len(got) != 0 {
		t.Fatalf("entities without cache: %v", values(got))
	}
}

func TestCompleteTemplateSearch(t *testing.T) {
	// No subcommand starts with "execute"; BM25 over template descriptions finds exec.
	got := complete(t, completeSession(t), "docker execute", 3)
	if len(got) == 0 || got[0].Text != "docker exec -it api sh" || got[0].Replace != [2]int{0, 14} {
		t.Fatalf("got %+v", got)
	}
}

func TestCompleteLimit(t *testing.T) {
	if got := complete(t, completeSession(t), "kubectl ", 2); len(got) != 2 {
		t.Fatalf("got %v", values(got))
	}
}

func BenchmarkComplete(b *testing.B) {
	s := completeSession(b)
	m := newModelTB(b)
	lines := []string{"kubectl ge", "kubectl logs w", "kubectl get pods -n ", "docker run --", "docker execute"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l := lines[i%len(lines)]
		m.Complete(context.Background(), core.CompletionRequest{Line: l, Cursor: len(l), Session: s}, 5)
	}
}

// TestCompleteLatencyP95 enforces SC-002's compute budget (< 5 ms p95) for completions.
func TestCompleteLatencyP95(t *testing.T) {
	s := completeSession(t)
	m := newModelTB(t)
	lines := []string{"kubectl ge", "kubectl logs w", "kubectl get pods -n ", "docker run --", "docker execute"}
	var d []time.Duration
	for i := 0; i < 500; i++ {
		l := lines[i%len(lines)]
		start := time.Now()
		m.Complete(context.Background(), core.CompletionRequest{Line: l, Cursor: len(l), Session: s}, 5)
		d = append(d, time.Since(start))
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	if p95 := d[len(d)*95/100]; p95 > 5*time.Millisecond {
		t.Fatalf("p95 %v", p95)
	}
}
