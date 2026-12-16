package shell

import (
	"strings"

	"github.com/italo-batista/mcli/internal/core"
)

// refreshCompletions recomputes the completion dropdown for the current input. The
// strategy reads only cached data, so this runs inline within the keystroke budget
// (p95 < 5 ms, see BenchmarkComplete) and needs no debounce.
func (m *Model) refreshCompletions() {
	m.comp, m.compSel = nil, 0
	if m.compOff || len(m.input) == 0 || m.cursor != len(m.input) {
		return
	}
	line := string(m.input)
	m.comp = m.s.Complete(m.ctx, core.CompletionRequest{Line: line, Cursor: len(line)})
}

// selected returns the highlighted completion, if any.
func (m *Model) selected() (core.Suggestion, bool) {
	if len(m.comp) == 0 || m.compSel >= len(m.comp) {
		return core.Suggestion{}, false
	}
	return m.comp[m.compSel], true
}

// acceptCompletion replaces the token under the cursor with the selected completion
// (plus a separating space). It only edits the input line; it never executes.
func (m *Model) acceptCompletion() {
	sg, ok := m.selected()
	if !ok {
		return
	}
	line := string(m.input)
	from, to := sg.Replace[0], sg.Replace[1]
	if from < 0 || to > len(line) || from > to {
		return
	}
	text := sg.Text
	if !strings.HasSuffix(text, "=") {
		text += " "
	}
	m.setLine(line[:from] + text + line[to:])
}

// ghost returns the not-yet-typed remainder of the selected completion, shown dimmed
// after the cursor. It is empty when the completion does not extend the typed prefix.
func (m *Model) ghost() string {
	sg, ok := m.selected()
	if !ok || m.cursor != len(m.input) {
		return ""
	}
	line := string(m.input)
	from, to := sg.Replace[0], sg.Replace[1]
	if from < 0 || to > len(line) || from > to {
		return ""
	}
	typed := line[from:to]
	if !strings.HasPrefix(sg.Text, typed) {
		return ""
	}
	return sg.Text[len(typed):]
}
