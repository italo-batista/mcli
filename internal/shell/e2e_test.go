package shell

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/entities"
	mexec "github.com/italo-batista/mcli/internal/exec"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/recommender"
	"github.com/italo-batista/mcli/internal/recommender/defaultmodel"
	"github.com/italo-batista/mcli/internal/registry"
	"github.com/italo-batista/mcli/internal/telemetry"
	"github.com/italo-batista/mcli/internal/testutil"
)

// seedPlugin loads the official seed package (catalog + priors) as published.
func seedPlugin(t *testing.T, name string, runner core.Runner) *plugin.Plugin {
	t.Helper()
	out := t.TempDir()
	ix, err := registry.BuildDist(filepath.Join(testutil.RepoRoot(t), "registry-seed", "plugins"), out, "", time.Unix(0, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ix.Plugins {
		if p.Name == name {
			b, err := os.ReadFile(filepath.Join(out, p.Versions[0].URL))
			if err != nil {
				t.Fatal(err)
			}
			pl, err := plugin.Load(b, runner)
			if err != nil {
				t.Fatal(err)
			}
			return pl
		}
	}
	t.Fatalf("seed plugin %s not found", name)
	return nil
}

// ptyExecutor runs the command for real in a PTY (stdin is an idle pipe).
func ptyExecutor(t *testing.T) Executor {
	return func(r Route, dir string) tea.Cmd {
		return func() tea.Msg {
			in, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer in.Close()
			defer w.Close()
			c := &mexec.PTYCommand{Argv: r.Argv, Dir: dir}
			c.SetStdin(in)
			c.SetStdout(io.Discard)
			started := time.Now()
			err = c.Run()
			return DoneMsg{Route: r, ExitCode: c.ExitCode, Duration: c.Duration, Tail: c.Tail(), Started: started, Err: err}
		}
	}
}

// TestE2ECrashLoopSuggestion covers quickstart Scenario 2 / SC-003 / SC-004: after
// `kubectl get pods` in a cluster with failing pods, the top suggestion diagnoses a
// real failing pod in the active namespace, and it is ready within 300 ms.
func TestE2ECrashLoopSuggestion(t *testing.T) {
	dir := testutil.BuildFakeCLI(t, "kubectl", "docker")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/bin:/usr/bin")
	t.Setenv("FAKECLI_SCENARIO", "crashloop")
	runner := mexec.Runner{}
	k := seedPlugin(t, "kubectl", runner)
	plugins := []core.CLIPlugin{k}
	ents := entities.NewManager(plugins, entities.Options{TTL: 5 * time.Second, Timeout: 1500 * time.Millisecond, Metrics: telemetry.NewRegistry()})
	st, err := defaultmodel.New(recommender.Deps{Metrics: telemetry.NewRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	s := NewSession(Options{Dir: home, Home: home, Plugins: plugins, Entities: ents, Strategy: st, Limit: 5})
	defer s.Close()
	m := NewModel(context.Background(), s, ptyExecutor(t))
	drain(t, m, m.Init())
	ents.Wait() // warm-up probes (context → active namespace "shop")
	if ns := s.ActiveScope("kubectl"); ns != "shop" {
		t.Fatalf("active namespace %q", ns)
	}

	typeText(t, m, "kubectl get pods")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	// The sequence is [echo, exec]; run it and time from command end to suggestions.
	var done DoneMsg
	for _, msg := range collect(cmd) {
		if d, ok := msg.(DoneMsg); ok {
			done = d
		}
	}
	if done.ExitCode != 0 {
		t.Fatalf("kubectl get pods exit %d: %s", done.ExitCode, done.Tail)
	}
	start := time.Now()
	_, next := m.Update(done)
	drain(t, m, next)
	elapsed := time.Since(start)

	got := m.Next()
	if len(got) == 0 {
		t.Fatal("no suggestions")
	}
	failing := regexp.MustCompile(`^kubectl (logs( --previous)?|describe pod) (api-7f9c6d5b4-x2k8p|worker-2|migrate-job-abc12) -n shop$`)
	if !failing.MatchString(got[0].Text) {
		var all []string
		for _, g := range got {
			all = append(all, g.Text+" ("+g.Reason+")")
		}
		t.Fatalf("top suggestion %q does not target a failing pod; all: %v", got[0].Text, all)
	}
	for _, g := range got {
		t.Logf("%-50s %.3f %s", g.Text, g.Score, g.Reason)
	}
	if elapsed > 300*time.Millisecond {
		t.Fatalf("suggestions took %v (> 300 ms)", elapsed)
	}
	// Filling does not execute; Enter runs exactly the filled line.
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}, Alt: true})
	if m.Line() != got[0].Text {
		t.Fatalf("filled %q", m.Line())
	}
}

// collect runs a command tree and returns all leaf messages (without feeding them back).
func collect(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if cmds, ok := asCmds(msg); ok {
		var out []tea.Msg
		for _, c := range cmds {
			out = append(out, collect(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}
