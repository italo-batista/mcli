package shell

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/italo-batista/mcli/internal/core"
)

func TestGhostTextAndTabAccept(t *testing.T) {
	m, rec, _ := newTestModel(t, "kubectl")
	typeText(t, m, "kubectl ge")
	if m.ghost() != "t" {
		t.Fatalf("ghost %q (comp %v)", m.ghost(), m.comp)
	}
	if !strings.Contains(m.View(), "get") {
		t.Fatalf("view %q", m.View())
	}
	press(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if m.Line() != "kubectl get " || len(rec.routes) != 0 {
		t.Fatalf("line %q routes %v", m.Line(), rec.routes)
	}
}

func TestRightArrowAcceptsAtEndOnly(t *testing.T) {
	m, _, _ := newTestModel(t, "kubectl")
	typeText(t, m, "kubectl ge")
	press(t, m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.ghost() != "" || len(m.comp) != 0 {
		t.Fatal("completions shown with cursor inside the line")
	}
	press(t, m, tea.KeyMsg{Type: tea.KeyRight}) // moves the cursor back to the end
	if m.Line() != "kubectl ge" {
		t.Fatalf("line %q", m.Line())
	}
	press(t, m, tea.KeyMsg{Type: tea.KeyBackspace})
	typeText(t, m, "e") // recompute at the end
	press(t, m, tea.KeyMsg{Type: tea.KeyRight})
	if m.Line() != "kubectl get " {
		t.Fatalf("line %q", m.Line())
	}
}

func TestDropdownNavigationAndEsc(t *testing.T) {
	m, _, _ := newTestModel(t, "kubectl")
	typeText(t, m, "kubectl ")
	if len(m.comp) < 2 {
		t.Fatalf("dropdown %v", m.comp)
	}
	first := m.comp[0].Text
	press(t, m, tea.KeyMsg{Type: tea.KeyDown})
	if m.compSel != 1 {
		t.Fatalf("sel %d", m.compSel)
	}
	second := m.comp[1].Text
	press(t, m, tea.KeyMsg{Type: tea.KeyUp})
	press(t, m, tea.KeyMsg{Type: tea.KeyUp}) // wraps to the last item
	if m.compSel != len(m.comp)-1 {
		t.Fatalf("wrap sel %d", m.compSel)
	}
	press(t, m, tea.KeyMsg{Type: tea.KeyDown})
	press(t, m, tea.KeyMsg{Type: tea.KeyDown})
	press(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if m.Line() != "kubectl "+second+" " {
		t.Fatalf("line %q (first %q second %q)", m.Line(), first, second)
	}
	typeText(t, m, "p")
	press(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.comp) != 0 || m.ghost() != "" {
		t.Fatal("Esc did not close the dropdown")
	}
	typeText(t, m, "o") // typing reopens
	if m.compOff {
		t.Fatal("dropdown stayed dismissed after typing")
	}
}

func TestArrowsFallBackToHistoryWhenDropdownClosed(t *testing.T) {
	m, _, _ := newTestModel(t, "kubectl")
	typeText(t, m, "echo hi")
	press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m.running = false
	if len(m.comp) != 0 {
		t.Fatal("dropdown open on empty line")
	}
	press(t, m, tea.KeyMsg{Type: tea.KeyUp})
	if m.Line() != "echo hi" {
		t.Fatalf("history %q", m.Line())
	}
}

func TestAcceptNeverExecutesAndEnterRunsTypedLine(t *testing.T) {
	m, rec, _ := newTestModel(t, "kubectl")
	typeText(t, m, "kubectl ge")
	press(t, m, tea.KeyMsg{Type: tea.KeyEnter}) // dropdown open: Enter runs what was typed
	if len(rec.routes) != 1 || rec.routes[0].Line != "kubectl ge" {
		t.Fatalf("routes %+v", rec.routes)
	}
}

func TestDropdownHidesNextPanel(t *testing.T) {
	m, _, _ := newTestModel(t, "kubectl")
	if len(m.Next()) == 0 {
		t.Fatal("no next suggestions")
	}
	typeText(t, m, "kubectl ")
	v := m.View()
	if strings.Contains(v, "next:") || !strings.Contains(v, "get") {
		t.Fatalf("view %q", v)
	}
}

func TestGhostIgnoresNonPrefixCompletion(t *testing.T) {
	m, _, _ := newTestModel(t, "kubectl")
	m.input = []rune("docker execute")
	m.cursor = len(m.input)
	m.comp = []core.Suggestion{{Text: "docker exec -it api sh", Replace: [2]int{0, 14}}}
	if m.ghost() != "" {
		t.Fatalf("ghost %q", m.ghost())
	}
	m.acceptCompletion()
	if m.Line() != "docker exec -it api sh " {
		t.Fatalf("line %q", m.Line())
	}
}
