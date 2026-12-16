package shell

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/recommender"
	"github.com/italo-batista/mcli/internal/recommender/defaultmodel"
	"github.com/italo-batista/mcli/internal/telemetry"
	"github.com/italo-batista/mcli/internal/testutil"
)

type recorder struct{ routes []Route }

func (r *recorder) exec(rt Route, dir string) tea.Cmd {
	r.routes = append(r.routes, rt)
	return nil // the test delivers DoneMsg itself
}

func testPlugins(t *testing.T, names ...string) []core.CLIPlugin {
	t.Helper()
	var ps []core.CLIPlugin
	for _, n := range names {
		p, err := plugin.Load(testutil.ReadFile(t, "internal/plugin/testdata/"+n+".json"), testutil.NewFakeRunner())
		if err != nil {
			t.Fatal(err)
		}
		ps = append(ps, p)
	}
	return ps
}

func newTestModel(t *testing.T, names ...string) (*Model, *recorder, *Session) {
	t.Helper()
	ps := testPlugins(t, names...)
	st, err := defaultmodel.New(recommender.Deps{Metrics: telemetry.NewRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s := NewSession(Options{Dir: dir, Home: dir, Plugins: ps, Strategy: st, Limit: 3})
	rec := &recorder{}
	m := NewModel(context.Background(), s, rec.exec)
	drain(t, m, m.Init())
	return m, rec, s
}

// drain runs cmd (recursively through batches/sequences) and feeds internal messages
// back into the model. It returns every message produced.
func drain(t *testing.T, m *Model, cmd tea.Cmd) []tea.Msg {
	t.Helper()
	if cmd == nil {
		return nil
	}
	msg := runBounded(cmd)
	if msg == nil {
		return nil
	}
	var out []tea.Msg
	if cmds, ok := asCmds(msg); ok {
		for _, c := range cmds {
			out = append(out, drain(t, m, c)...)
		}
		return out
	}
	out = append(out, msg)
	switch msg.(type) {
	case suggestionsMsg, finishedMsg, DoneMsg:
		_, next := m.Update(msg)
		out = append(out, drain(t, m, next)...)
	}
	return out
}

// runBounded runs cmd but gives up on long-lived waiters (e.g. waitNotice when no
// notice ever comes) so drain cannot block a test forever.
func runBounded(cmd tea.Cmd) tea.Msg {
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	select {
	case msg := <-ch:
		return msg
	case <-time.After(3 * time.Second):
		return nil
	}
}

// asCmds unwraps tea.BatchMsg and bubbletea's internal sequence message.
func asCmds(msg tea.Msg) ([]tea.Cmd, bool) {
	v := reflect.ValueOf(msg)
	if v.Kind() != reflect.Slice || v.Type().Elem() != reflect.TypeOf(tea.Cmd(nil)) {
		return nil, false
	}
	out := make([]tea.Cmd, v.Len())
	for i := range out {
		out[i] = v.Index(i).Interface().(tea.Cmd)
	}
	return out, true
}

func typeText(t *testing.T, m *Model, s string) {
	for _, r := range s {
		k := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
		if r == ' ' {
			k = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
		}
		_, cmd := m.Update(k)
		drain(t, m, cmd)
	}
}

func press(t *testing.T, m *Model, k tea.KeyMsg) []tea.Msg {
	_, cmd := m.Update(k)
	return drain(t, m, cmd)
}

func hasQuit(msgs []tea.Msg) bool {
	for _, x := range msgs {
		if _, ok := x.(tea.QuitMsg); ok {
			return true
		}
	}
	return false
}

func TestSuggestionFillNeverExecutes(t *testing.T) {
	m, rec, _ := newTestModel(t, "kubectl")
	if len(m.Next()) == 0 {
		t.Fatal("no cold-start suggestions")
	}
	want := m.Next()[0].Text
	press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}, Alt: true})
	if m.Line() != want {
		t.Fatalf("line %q, want %q", m.Line(), want)
	}
	if len(rec.routes) != 0 {
		t.Fatal("filling a suggestion executed a command")
	}
	// Out-of-range Alt+digit does nothing.
	press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'9'}, Alt: true})
	if m.Line() != want || len(rec.routes) != 0 {
		t.Fatal("Alt+9 changed state")
	}
}

func TestEnterExecutesExactlyTheLine(t *testing.T) {
	m, rec, _ := newTestModel(t, "kubectl")
	typeText(t, m, "kubectl get pods -n shop")
	press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(rec.routes) != 1 || rec.routes[0].Line != "kubectl get pods -n shop" || rec.routes[0].Kind != RoutePlugin {
		t.Fatalf("routes %+v", rec.routes)
	}
	if m.Line() != "" || m.View() != "" {
		t.Fatalf("while running: line %q view %q", m.Line(), m.View())
	}
	// Keys are ignored while the child owns the terminal.
	press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if m.Line() != "" {
		t.Fatal("input accepted while running")
	}
}

func TestCtrlCNeverExits(t *testing.T) {
	m, _, _ := newTestModel(t, "kubectl")
	typeText(t, m, "kubectl ge")
	msgs := press(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if hasQuit(msgs) || m.Line() != "" {
		t.Fatalf("ctrl-c: quit=%v line=%q", hasQuit(msgs), m.Line())
	}
	if hasQuit(press(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})) {
		t.Fatal("ctrl-c on empty line quit")
	}
}

func TestCtrlDExitsOnlyOnEmptyLine(t *testing.T) {
	m, _, _ := newTestModel(t, "kubectl")
	typeText(t, m, "ab")
	press(t, m, tea.KeyMsg{Type: tea.KeyLeft})
	if hasQuit(press(t, m, tea.KeyMsg{Type: tea.KeyCtrlD})) || m.Line() != "a" {
		t.Fatalf("ctrl-d with text: line %q", m.Line())
	}
	press(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	if !hasQuit(press(t, m, tea.KeyMsg{Type: tea.KeyCtrlD})) {
		t.Fatal("ctrl-d on empty line did not quit")
	}
}

func TestExitBuiltinAndCD(t *testing.T) {
	m, rec, s := newTestModel(t, "kubectl")
	sub := t.TempDir()
	typeText(t, m, "cd "+sub)
	press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if s.WorkDir() != sub || len(rec.routes) != 0 {
		t.Fatalf("cd: dir %q routes %v", s.WorkDir(), rec.routes)
	}
	typeText(t, m, "exit")
	if !hasQuit(press(t, m, tea.KeyMsg{Type: tea.KeyEnter})) {
		t.Fatal("exit did not quit")
	}
}

func TestNoticesRenderAndClear(t *testing.T) {
	m, _, _ := newTestModel(t, "kubectl")
	m.Update(noticeMsg{Plugin: "kubectl", Text: "kubectl: cluster unreachable — suggestions without live entities"})
	if !strings.Contains(m.View(), "cluster unreachable") {
		t.Fatalf("view %q", m.View())
	}
	m.Update(noticeMsg{Plugin: "kubectl", Clear: true})
	if strings.Contains(m.View(), "unreachable") {
		t.Fatal("notice not cleared")
	}
}

func TestOnlyActivePluginSuggestionsAndFinish(t *testing.T) {
	m, rec, s := newTestModel(t, "kubectl")
	for _, sg := range m.Next() {
		if !strings.HasPrefix(sg.Text, "kubectl ") {
			t.Fatalf("inactive plugin suggestion %q", sg.Text)
		}
	}
	typeText(t, m, "kubectl describe pod missing -n shop")
	press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	msgs := drain(t, m, func() tea.Msg {
		return DoneMsg{Route: rec.routes[0], ExitCode: 1, Duration: time.Millisecond, Started: time.Now(),
			Tail: []byte(`Error from server (NotFound): pods "missing" not found`)}
	})
	_ = msgs
	if m.running {
		t.Fatal("still running after DoneMsg")
	}
	last, ok := s.Last()
	if !ok || last.ExitCode != 1 || last.Parsed.Signature == "" {
		t.Fatalf("last %+v", last)
	}
	if len(s.Signals()) == 0 {
		t.Fatal("signals not extracted")
	}
	if len(m.Next()) == 0 || m.Next()[0].Text != "kubectl get pods -n shop" {
		t.Fatalf("suggestions after error %v", m.Next())
	}
	if !strings.Contains(m.View(), "[1] kubectl get pods -n shop") {
		t.Fatalf("view %q", m.View())
	}
}

func TestHistoryNavigation(t *testing.T) {
	m, _, _ := newTestModel(t, "kubectl")
	for _, l := range []string{"echo one", "echo two"} {
		typeText(t, m, l)
		press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		m.running = false
	}
	typeText(t, m, "dra")
	press(t, m, tea.KeyMsg{Type: tea.KeyUp})
	if m.Line() != "echo two" {
		t.Fatalf("up: %q", m.Line())
	}
	press(t, m, tea.KeyMsg{Type: tea.KeyUp})
	press(t, m, tea.KeyMsg{Type: tea.KeyUp})
	if m.Line() != "echo one" {
		t.Fatalf("up up: %q", m.Line())
	}
	press(t, m, tea.KeyMsg{Type: tea.KeyDown})
	press(t, m, tea.KeyMsg{Type: tea.KeyDown})
	if m.Line() != "dra" {
		t.Fatalf("back to draft: %q", m.Line())
	}
}

func TestPasteSanitized(t *testing.T) {
	m, rec, _ := newTestModel(t, "kubectl")
	press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("kubectl get\npods\x1b")})
	if m.Line() != "kubectl get pods" || len(rec.routes) != 0 {
		t.Fatalf("pasted line %q routes %v", m.Line(), rec.routes)
	}
}
