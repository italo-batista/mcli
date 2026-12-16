package shell

// refreshCompletions recomputes the completion dropdown for the current input.
// Autocomplete ranking is implemented with user story 3.
func (m *Model) refreshCompletions() {
	m.comp, m.compSel = nil, 0
}

// acceptCompletion applies the selected completion to the input line.
func (m *Model) acceptCompletion() {}

// ghost returns the remaining text of the selected completion shown after the cursor.
func (m *Model) ghost() string { return "" }
