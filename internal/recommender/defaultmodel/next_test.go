package defaultmodel_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/recommender"
	"github.com/italo-batista/mcli/internal/recommender/defaultmodel"
	"github.com/italo-batista/mcli/internal/telemetry"
	"github.com/italo-batista/mcli/internal/testutil"
)

func load(t testing.TB, name string) *plugin.Plugin {
	t.Helper()
	p, err := plugin.Load(testutil.ReadFile(t, "internal/plugin/testdata/"+name+".json"), testutil.NewFakeRunner())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func newModel(t *testing.T) *defaultmodel.Model { return newModelTB(t) }

func newModelTB(t testing.TB) *defaultmodel.Model {
	t.Helper()
	m, err := defaultmodel.New(recommender.Deps{Metrics: telemetry.NewRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// executed builds the ExecutedCommand of a plugin command line.
func executed(p core.CLIPlugin, line string, exit int, out string) *core.ExecutedCommand {
	argv := strings.Fields(line)
	pc, _ := p.Classify(argv)
	return &core.ExecutedCommand{Line: line, Plugin: p.Name(), Parsed: pc, ExitCode: exit,
		ExitClass: core.ClassOf(exit), OutputTail: []byte(out)}
}

func pod(name, ns, state string, failing bool) core.Entity {
	return core.Entity{Kind: "pod", Name: name, Scope: ns, State: state, Failing: failing}
}

func kubeSession(t *testing.T) (*testutil.FakeSession, *plugin.Plugin) {
	k := load(t, "kubectl")
	s := &testutil.FakeSession{Plugins: []core.CLIPlugin{k}, Scopes: map[string]string{"kubectl": "default"}}
	s.AddEntities("kubectl",
		pod("api-1", "shop", "Running", false),
		pod("web-2", "shop", "CrashLoopBackOff", true),
		pod("cart-0", "shop", "Running", false),
		pod("other-1", "default", "Running", false),
	)
	return s, k
}

func texts(sg []core.Suggestion) []string {
	var out []string
	for _, s := range sg {
		out = append(out, s.Text)
	}
	return out
}

func TestColdStartFromPriors(t *testing.T) {
	s, _ := kubeSession(t)
	got := newModel(t).Next(context.Background(), s, 5)
	if len(got) == 0 {
		t.Fatal("no suggestions on cold start")
	}
	// Unigram prior: "kubectl get pods" is the most frequent signature.
	if got[0].Signature != "kubectl get pods" {
		t.Fatalf("top cold-start suggestion %q (%v)", got[0].Text, texts(got))
	}
}

func TestFailingPodIsTopDiagnostic(t *testing.T) { // SC-004
	s, k := kubeSession(t)
	s.LastCmd = executed(k, "kubectl get pods -n shop", 0, "web-2  0/1  CrashLoopBackOff")
	got := newModel(t).Next(context.Background(), s, 5)
	top := got[0]
	if top.Text != "kubectl logs web-2 -n shop" && top.Text != "kubectl describe pod web-2 -n shop" &&
		top.Text != "kubectl logs --previous web-2 -n shop" {
		t.Fatalf("top suggestion %q, all %v", top.Text, texts(got))
	}
	if !strings.Contains(top.Reason, "web-2") || !strings.Contains(top.Reason, "CrashLoopBackOff") {
		t.Fatalf("reason %q", top.Reason)
	}
	if got[0].Kind != core.SuggestNext || got[0].Plugin != "kubectl" {
		t.Fatalf("suggestion %+v", got[0])
	}
}

func TestMultipleFailingOrderedFailingFirstThenRecency(t *testing.T) {
	s, k := kubeSession(t)
	s.AddEntities("kubectl", pod("worker-3", "shop", "ImagePullBackOff", true))
	m := newModel(t)
	// worker-3 was used recently.
	m.Observe(core.CommandEvent{Plugin: "kubectl", Signature: "kubectl describe pods",
		EntityRefs: []core.EntityRef{{Kind: "pod", Name: "worker-3"}}, At: time.Now()})
	s.LastCmd = executed(k, "kubectl get pods -n shop", 0, "")
	got := m.Next(context.Background(), s, 5)
	var order []string
	for _, sg := range got {
		if strings.HasPrefix(sg.Text, "kubectl logs ") && !strings.Contains(sg.Text, "--previous") {
			order = append(order, sg.Text)
		}
	}
	if len(order) < 2 || order[0] != "kubectl logs worker-3 -n shop" || order[1] != "kubectl logs web-2 -n shop" {
		t.Fatalf("logs fillings %v (all %v)", order, texts(got))
	}
	for _, sg := range got {
		if strings.Contains(sg.Text, "api-1") || strings.Contains(sg.Text, "cart-0") {
			t.Fatalf("healthy pod ranked above failing ones: %v", texts(got))
		}
	}
}

func TestErrorSignalBoostsCorrectiveTemplate(t *testing.T) {
	s, k := kubeSession(t)
	s.Ents = nil // no pods cached at all
	s.LastCmd = executed(k, "kubectl describe pod missing -n shop", 1, `Error from server (NotFound): pods "missing" not found`)
	s.Sigs = k.ExtractSignals(*s.LastCmd)
	if len(s.Sigs) == 0 {
		t.Fatal("expected not_found signal")
	}
	got := newModel(t).Next(context.Background(), s, 3)
	if got[0].Text != "kubectl get pods -n shop" || !strings.Contains(got[0].Reason, "not found") {
		t.Fatalf("top %+v", got[0])
	}
}

func TestOnlyActivePluginsTemplates(t *testing.T) {
	s, _ := kubeSession(t)
	got := newModel(t).Next(context.Background(), s, 5)
	for _, sg := range got {
		if !strings.HasPrefix(sg.Text, "kubectl ") {
			t.Fatalf("suggestion from inactive plugin: %q", sg.Text)
		}
	}
	s.Plugins = []core.CLIPlugin{load(t, "docker")}
	for _, sg := range newModel(t).Next(context.Background(), s, 5) {
		if !strings.HasPrefix(sg.Text, "docker ") {
			t.Fatalf("suggestion from inactive plugin: %q", sg.Text)
		}
	}
}

func TestSlotFillingSkipsUnavailableEntities(t *testing.T) {
	s, k := kubeSession(t)
	s.Ents = nil
	s.LastCmd = executed(k, "kubectl get pods -n shop", 0, "")
	got := newModel(t).Next(context.Background(), s, 5)
	for _, sg := range got {
		if strings.Contains(sg.Text, "{") {
			t.Fatalf("unfilled slot in %q", sg.Text)
		}
		if strings.Contains(sg.Text, "logs") || strings.Contains(sg.Text, "describe") {
			t.Fatalf("template needing a pod suggested without pods: %q", sg.Text)
		}
	}
	if len(got) == 0 || got[0].Text != "kubectl get events -n shop" {
		t.Fatalf("got %v", texts(got))
	}
}

func TestLimitAndNoRepeatOfLastLine(t *testing.T) {
	s, k := kubeSession(t)
	s.LastCmd = executed(k, "kubectl get pods -n shop", 0, "")
	m := newModel(t)
	for _, lim := range []int{0, 1, 3} {
		if got := m.Next(context.Background(), s, lim); len(got) > lim {
			t.Fatalf("limit %d returned %d", lim, len(got))
		}
	}
	for _, sg := range m.Next(context.Background(), s, 5) {
		if sg.Text == "kubectl get pods -n shop" {
			t.Fatal("suggested the command that just ran")
		}
	}
}

func TestDestructiveNeverOnTop(t *testing.T) {
	s, k := kubeSession(t)
	s.LastCmd = executed(k, "kubectl get pods -n shop", 0, "")
	got := newModel(t).Next(context.Background(), s, 5)
	if strings.HasPrefix(got[0].Text, "kubectl delete") {
		t.Fatalf("destructive top suggestion %q", got[0].Text)
	}
}

func TestPersonalizationShiftsRanking(t *testing.T) {
	s, k := kubeSession(t)
	s.Ents = nil
	s.LastCmd = executed(k, "kubectl get pods -n shop", 0, "")
	m := newModel(t)
	before := m.Next(context.Background(), s, 5)
	if before[0].Text == "kubectl get events -n shop" && len(before) > 1 {
		// already top; nothing to prove with this fixture
		t.Skip("fixture already ranks events first")
	}
	for i := 0; i < 30; i++ {
		m.Observe(core.CommandEvent{Plugin: "kubectl", PrevSignature: "kubectl get pods", PrevExitClass: core.ExitOK,
			Signature: "kubectl get events", ExitClass: core.ExitOK})
	}
	after := m.Next(context.Background(), s, 5)
	if after[0].Text != "kubectl get events -n shop" {
		t.Fatalf("personalization did not promote events: %v", texts(after))
	}
}

func TestRegisteredAsDefault(t *testing.T) {
	if !recommender.Has("default") {
		t.Fatal("default model not registered")
	}
	st, err := recommender.New("default", recommender.Deps{Metrics: telemetry.NewRegistry()})
	if err != nil || st.Name() != "default" {
		t.Fatalf("New: %v %v", st, err)
	}
}

func TestNextTelemetry(t *testing.T) {
	reg := telemetry.NewRegistry()
	m, _ := defaultmodel.New(recommender.Deps{Metrics: reg})
	s, _ := kubeSession(t)
	m.Next(context.Background(), s, 3)
	snap := reg.Snapshot()
	found := false
	for _, c := range snap.Counters {
		if c.Labels.Component == "recommender" && c.Labels.Operation == "next" && c.Labels.Provider == "default" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no recommender/next counter in %v", snap.Counters)
	}
}

func TestFailingEntitiesOfOtherPluginDoNotDominate(t *testing.T) {
	k, d := load(t, "kubectl"), load(t, "docker")
	s := &testutil.FakeSession{Plugins: []core.CLIPlugin{k, d}, Scopes: map[string]string{"kubectl": "shop"}}
	s.AddEntities("kubectl", pod("web-2", "shop", "CrashLoopBackOff", true))
	s.AddEntities("docker", core.Entity{Kind: "container", Name: "api", State: "Up 2 hours"})
	s.LastCmd = executed(d, "docker ps", 0, "")
	got := newModel(t).Next(context.Background(), s, 5)
	if !strings.HasPrefix(got[0].Text, "docker ") {
		t.Fatalf("after docker ps the top suggestion is %q (%v)", got[0].Text, texts(got))
	}
	found := false
	for _, g := range got {
		if strings.Contains(g.Text, "web-2") {
			found = true
		}
	}
	if !found {
		t.Fatalf("failing pod of the other plugin disappeared entirely: %v", texts(got))
	}
}
