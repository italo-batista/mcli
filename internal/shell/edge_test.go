package shell

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin/catalog"
)

// Bug-hunt regression tests (specs/001-cli-assistant-v1/bug-hunt.md): edge inputs must
// never panic, block or produce invalid replace ranges.

var edgeLines = []string{
	"",
	" ",
	"\t",
	"kubectl",
	"kubectl ",
	`kubectl logs "unterminated`,
	`kubectl logs 'x`,
	`kubectl logs \`,
	"kubectl logs pód-ñ-日本",
	"docker run --env=ÄÖÜ=1 ",
	"kubectl -n",
	"kubectl -n ",
	"kubectl --namespace=shop get po",
	"kubectl -- logs",
	"-- --",
	"🙂",
	"docker 🙂 ",
	strings.Repeat("a", 10000),
	"kubectl get pods " + strings.Repeat("x ", 2000),
}

func TestEdgeInputsRouteAndAnalyze(t *testing.T) {
	ps := testPlugins(t, "kubectl", "docker")
	for _, l := range edgeLines {
		r := RouteLine(l, ps)
		if strings.TrimSpace(l) == "" && r.Kind != RouteEmpty {
			t.Errorf("%q: kind %v", l, r.Kind)
		}
		for _, cur := range []int{-1, 0, len(l) / 2, len(l), len(l) + 5} {
			a, ok := catalog.Analyze(l, cur, ps)
			if ok && (a.Request.TokenFrom < 0 || a.Request.TokenFrom > a.Request.Cursor || a.Request.Cursor > len(l)) {
				t.Errorf("%q cursor %d: bad range %d..%d", trunc(l), cur, a.Request.TokenFrom, a.Request.Cursor)
			}
		}
	}
}

func TestEdgeInputsModel(t *testing.T) {
	m, rec, _ := newTestModel(t, "kubectl", "docker")
	for _, l := range edgeLines {
		start := time.Now()
		press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(l)})
		for _, k := range []tea.KeyType{tea.KeyLeft, tea.KeyHome, tea.KeyEnd, tea.KeyTab, tea.KeyCtrlW, tea.KeyBackspace, tea.KeyDelete, tea.KeyRight, tea.KeyUp, tea.KeyDown} {
			press(t, m, tea.KeyMsg{Type: k})
			_ = m.View()
			if m.cursor < 0 || m.cursor > len(m.input) {
				t.Fatalf("%q: cursor %d outside input of %d runes", trunc(l), m.cursor, len(m.input))
			}
		}
		if d := time.Since(start); d > time.Second {
			t.Fatalf("%q: editing took %v", trunc(l), d)
		}
		press(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
	}
	if len(rec.routes) != 0 {
		t.Fatalf("editing keys executed commands: %v", rec.routes)
	}
}

func TestEdgeCompletionAcceptKeepsUTF8(t *testing.T) {
	m, _, _ := newTestModel(t, "kubectl")
	m.input = []rune("kubectl logs ñ")
	m.cursor = len(m.input)
	line := string(m.input)
	m.comp = []core.Suggestion{{Text: "ñandú", Replace: [2]int{len(line) - len("ñ"), len(line)}}}
	if g := m.ghost(); g != "andú" {
		t.Fatalf("ghost %q", g)
	}
	m.acceptCompletion()
	if m.Line() != "kubectl logs ñandú " {
		t.Fatalf("line %q", m.Line())
	}
	// A stale suggestion with an out-of-range replace span is ignored, not a panic.
	m.comp = []core.Suggestion{{Text: "x", Replace: [2]int{5, 999}}}
	m.acceptCompletion()
	_ = m.ghost()
}

func trunc(s string) string {
	if len(s) > 40 {
		return s[:40] + "…"
	}
	return s
}
