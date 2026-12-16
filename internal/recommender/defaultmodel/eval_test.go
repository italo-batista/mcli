package defaultmodel_test

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/plugin/catalog"
	"github.com/italo-batista/mcli/internal/recommender"
	"github.com/italo-batista/mcli/internal/recommender/defaultmodel"
	"github.com/italo-batista/mcli/internal/registry"
	"github.com/italo-batista/mcli/internal/telemetry"
	"github.com/italo-batista/mcli/internal/testutil"
)

// Offline evaluation of the "default" model on public workflow sequences
// (training/data/workflows). Sessions are split deterministically: even-indexed
// sessions train the priors, odd-indexed sessions are held out for evaluation, so the
// cold-start score never sees the test transitions.

type withPriors struct {
	core.CLIPlugin
	pr core.Priors
}

func (w withPriors) Priors() core.Priors { return w.pr }
func (w withPriors) Version() string     { return w.CLIPlugin.Version() + "+eval" }

func seedPlugins(t *testing.T) map[string]*plugin.Plugin {
	t.Helper()
	out := t.TempDir()
	ix, err := registry.BuildDist(filepath.Join(testutil.RepoRoot(t), "registry-seed", "plugins"), out, "", time.Unix(0, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	ps := map[string]*plugin.Plugin{}
	for _, p := range ix.Plugins {
		b, err := os.ReadFile(filepath.Join(out, p.Versions[0].URL))
		if err != nil {
			t.Fatal(err)
		}
		pl, err := plugin.Load(b, testutil.NewFakeRunner())
		if err != nil {
			t.Fatal(err)
		}
		ps[p.Name] = pl
	}
	return ps
}

// readSessions parses sessions.txt: blank lines separate sessions, # starts comments.
func readSessions(t *testing.T, tool string) [][]string {
	t.Helper()
	f, err := os.Open(filepath.Join(testutil.RepoRoot(t), "training", "data", "workflows", tool, "sessions.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out [][]string
	var cur []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(l, "#"):
		case l == "":
			if len(cur) > 0 {
				out = append(out, cur)
				cur = nil
			}
		default:
			cur = append(cur, l)
		}
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func sigs(p core.CLIPlugin, session []string) []string {
	var out []string
	for _, l := range session {
		if pc, ok := p.Classify(catalog.Words(l)); ok && pc.Signature != "" {
			out = append(out, pc.Signature)
		}
	}
	return out
}

func trainPriors(p core.CLIPlugin, sessions [][]string) core.Priors {
	pr := core.Priors{Unigrams: map[string]float64{}, Transitions: map[string]map[string]float64{}}
	for _, s := range sessions {
		ss := sigs(p, s)
		for i, sig := range ss {
			pr.Unigrams[sig]++
			if i > 0 {
				k := core.TransitionKey(ss[i-1], core.ExitOK)
				if pr.Transitions[k] == nil {
					pr.Transitions[k] = map[string]float64{}
				}
				pr.Transitions[k][sig]++
			}
		}
	}
	return pr
}

type metrics struct {
	n                 int
	hit1, hit3, rrSum float64
}

func (m metrics) hit1Rate() float64 { return m.hit1 / float64(m.n) }
func (m metrics) hit3Rate() float64 { return m.hit3 / float64(m.n) }
func (m metrics) mrr() float64      { return m.rrSum / float64(m.n) }

// evaluate ranks the next signature after every transition of the held-out sessions.
// learn=true lets the model observe each held-out transition after predicting it.
func evaluate(t *testing.T, m *defaultmodel.Model, p core.CLIPlugin, sessions [][]string, learn bool) metrics {
	s := &testutil.FakeSession{Plugins: []core.CLIPlugin{p}, Scopes: map[string]string{p.Name(): "default"}}
	for _, k := range []core.EntityKind{"container", "image", "pod", "deployment", "service", "namespace", "context", "node", "volume", "network"} {
		s.AddEntities(p.Name(), core.Entity{Kind: k, Name: "x", Scope: "default"})
	}
	var res metrics
	for _, sess := range sessions {
		ss := sigs(p, sess)
		for i := 1; i < len(ss); i++ {
			prev := &core.ExecutedCommand{Plugin: p.Name(), Line: "\x00", ExitClass: core.ExitOK,
				Parsed: core.ParsedCommand{Plugin: p.Name(), Signature: ss[i-1]}}
			s.LastCmd = prev
			ranked := m.Next(context.Background(), s, 20)
			var order []string
			seen := map[string]bool{}
			for _, r := range ranked {
				if !seen[r.Signature] {
					seen[r.Signature] = true
					order = append(order, r.Signature)
				}
			}
			res.n++
			for rank, sig := range order {
				if sig == ss[i] {
					if rank == 0 {
						res.hit1++
					}
					if rank < 3 {
						res.hit3++
					}
					res.rrSum += 1 / float64(rank+1)
					break
				}
			}
			if learn {
				m.Observe(core.CommandEvent{Plugin: p.Name(), PrevSignature: ss[i-1], PrevExitClass: core.ExitOK,
					Signature: ss[i], ExitClass: core.ExitOK})
			}
		}
	}
	return res
}

func TestOfflineEvaluation(t *testing.T) {
	plugins := seedPlugins(t)
	for _, tool := range []string{"docker", "kubectl"} {
		t.Run(tool, func(t *testing.T) {
			all := readSessions(t, tool)
			var train, test [][]string
			for i, s := range all {
				if i%2 == 0 {
					train = append(train, s)
				} else {
					test = append(test, s)
				}
			}
			p := withPriors{plugins[tool], trainPriors(plugins[tool], train)}
			newM := func() *defaultmodel.Model {
				m, err := defaultmodel.New(recommender.Deps{Metrics: telemetry.NewRegistry()})
				if err != nil {
					t.Fatal(err)
				}
				return m
			}
			cold := evaluate(t, newM(), p, test, false)

			// A user who repeats their workflows: learn from one pass, evaluate the next.
			pers := newM()
			evaluate(t, pers, p, test, true)
			warm := evaluate(t, pers, p, test, false)

			t.Logf("%s: %d held-out transitions | cold Hit@1 %.2f Hit@3 %.2f MRR %.2f | personalized Hit@1 %.2f Hit@3 %.2f MRR %.2f",
				tool, cold.n, cold.hit1Rate(), cold.hit3Rate(), cold.mrr(), warm.hit1Rate(), warm.hit3Rate(), warm.mrr())
			if cold.n < 10 {
				t.Fatalf("too few held-out transitions: %d", cold.n)
			}
			if cold.hit3Rate() < 0.5 {
				t.Errorf("cold-start Hit@3 %.2f < 0.50", cold.hit3Rate())
			}
			if warm.mrr() <= cold.mrr() {
				t.Errorf("personalization did not improve MRR: %.3f -> %.3f", cold.mrr(), warm.mrr())
			}
		})
	}
}
