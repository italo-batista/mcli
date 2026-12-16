package shell

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	promptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("12")).Bold(true)
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	ghostStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	noticeStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	numStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("14")).Bold(true)
	selStyle    = lipgloss.NewStyle().Reverse(true)
	cursorStyle = lipgloss.NewStyle().Reverse(true)
)

// View implements tea.Model. While a command runs the view is empty so the child
// owns the terminal and the scrollback stays clean.
func (m *Model) View() string {
	if m.running || m.quitting {
		return ""
	}
	var b strings.Builder
	b.WriteString(m.promptText())
	b.WriteString(m.renderInput())
	if dd := m.renderDropdown(); dd != "" {
		b.WriteString("\n")
		b.WriteString(dd)
	} else if len(m.next) > 0 {
		b.WriteString("\n")
		b.WriteString(m.renderNext())
	}
	if m.notice != "" {
		b.WriteString("\n")
		b.WriteString(noticeStyle.Render("⚠ " + m.notice))
	}
	return b.String()
}

// renderInput draws the line with a block cursor and the completion ghost text.
func (m *Model) renderInput() string {
	before := string(m.input[:m.cursor])
	ghost := m.ghost()
	if m.cursor < len(m.input) {
		return before + cursorStyle.Render(string(m.input[m.cursor])) + string(m.input[m.cursor+1:])
	}
	if ghost != "" {
		r := []rune(ghost)
		return before + cursorStyle.Render(string(r[0])) + ghostStyle.Render(string(r[1:]))
	}
	return before + cursorStyle.Render(" ")
}

func (m *Model) renderNext() string {
	var b strings.Builder
	b.WriteString(dimStyle.Render("next:"))
	for i, s := range m.next {
		b.WriteString("\n  ")
		b.WriteString(numStyle.Render(fmt.Sprintf("[%d]", i+1)))
		b.WriteString(" ")
		b.WriteString(s.Text)
		if s.Reason != "" {
			b.WriteString(dimStyle.Render("  — " + s.Reason))
		}
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("  Alt+1..5 fills the line · Enter runs it"))
	return b.String()
}

func (m *Model) renderDropdown() string {
	if len(m.comp) == 0 {
		return ""
	}
	var b strings.Builder
	for i, s := range m.comp {
		if i > 0 {
			b.WriteString("\n")
		}
		label := s.Display
		if label == "" {
			label = s.Text
		}
		line := "  " + label
		if s.Reason != "" {
			line += dimStyle.Render("  " + s.Reason)
		}
		if i == m.compSel {
			line = selStyle.Render("  "+label) + dimStyle.Render("  "+s.Reason)
		}
		b.WriteString(line)
	}
	return b.String()
}
