package shell

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/entities"
	mexec "github.com/italo-batista/mcli/internal/exec"
)

// Executor turns a routed line into a tea.Cmd that runs it and eventually yields a
// DoneMsg. The default runs the line in a PTY via tea.Exec; tests inject fakes.
type Executor func(r Route, dir string) tea.Cmd

// DoneMsg reports a finished command.
type DoneMsg struct {
	Route    Route
	ExitCode int
	Duration time.Duration
	Tail     []byte
	Started  time.Time
	Err      error
}

// suggestionsMsg carries suggestions computed in the background.
type suggestionsMsg struct {
	seq  int
	list []core.Suggestion
}

type noticeMsg entities.Notice

// PTYExecutor runs plugin and shell commands with the full TTY.
func PTYExecutor(r Route, dir string) tea.Cmd {
	c := &mexec.PTYCommand{Argv: r.Argv, Dir: dir}
	started := time.Now()
	return tea.Exec(c, func(err error) tea.Msg {
		return DoneMsg{Route: r, ExitCode: c.ExitCode, Duration: c.Duration, Tail: c.Tail(), Started: started, Err: err}
	})
}

// Model is the bubbletea model of the interactive session.
type Model struct {
	s    *Session
	exec Executor
	ctx  context.Context

	input  []rune
	cursor int

	next     []core.Suggestion // post-command suggestions (numbered panel)
	seq      int               // ignores stale suggestion results
	notice   string
	running  bool
	histIdx  int // -1 when not browsing history
	draft    string
	width    int
	quitting bool

	reloader *Reloader

	// completion state (autocomplete)
	comp    []core.Suggestion
	compSel int
	compOff bool // completion list dismissed with Esc until the input changes
}

// NewModel builds the session model. exec may be nil (PTYExecutor).
func NewModel(ctx context.Context, s *Session, exec Executor) *Model {
	if exec == nil {
		exec = PTYExecutor
	}
	return &Model{s: s, exec: exec, ctx: ctx, histIdx: -1, width: 80}
}

// WithReloader enables live plugin reload.
func (m *Model) WithReloader(r *Reloader) *Model {
	m.reloader = r
	r.Prime()
	return m
}

// Init implements tea.Model: cold-start suggestions and notice subscription.
func (m *Model) Init() tea.Cmd {
	m.s.Warmup()
	return tea.Batch(m.suggest(), m.waitNotice(), m.reloadTick())
}

// Line returns the current input (tests).
func (m *Model) Line() string { return string(m.input) }

// Next returns the post-command suggestions shown (tests).
func (m *Model) Next() []core.Suggestion { return m.next }

// Notice returns the current notice (tests).
func (m *Model) Notice() string { return m.notice }

func (m *Model) suggest() tea.Cmd {
	m.seq++
	seq := m.seq
	return func() tea.Msg { return suggestionsMsg{seq: seq, list: m.s.Suggest(m.ctx)} }
}

func (m *Model) waitNotice() tea.Cmd {
	ch := m.s.Notices()
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		select {
		case n, ok := <-ch:
			if !ok {
				return nil
			}
			return noticeMsg(n)
		case <-m.ctx.Done():
			return nil
		}
	}
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case suggestionsMsg:
		if msg.seq == m.seq {
			m.next = msg.list
		}
	case noticeMsg:
		if msg.Clear {
			m.notice = ""
		} else {
			m.notice = msg.Text
		}
		return m, m.waitNotice()
	case DoneMsg:
		return m, m.finished(msg)
	case finishedMsg:
		m.running = false
		if m.reloader != nil {
			return m, tea.Batch(m.suggest(), m.checkReload())
		}
		return m, m.suggest()
	case reloadTickMsg:
		if m.running {
			return m, m.reloadTick()
		}
		return m, tea.Batch(m.checkReload(), m.reloadTick())
	case reloadedMsg:
		return m, m.applyReload(msg.plugins)
	case tea.KeyMsg:
		if m.running {
			return m, nil
		}
		return m, m.key(msg)
	}
	return m, nil
}

type finishedMsg struct{}

func (m *Model) finished(d DoneMsg) tea.Cmd {
	var cmds []tea.Cmd
	if d.Err != nil {
		cmds = append(cmds, tea.Println(errStyle.Render("mcli: "+d.Err.Error())))
	}
	if d.ExitCode != 0 {
		cmds = append(cmds, tea.Println(dimStyle.Render(fmt.Sprintf("exit status %d", d.ExitCode))))
	}
	// Bookkeeping (history, entity refresh, model update) runs off the UI goroutine.
	cmds = append(cmds, func() tea.Msg {
		m.s.Finish(m.ctx, d.Route, d.ExitCode, d.Duration, d.Tail, d.Started)
		return finishedMsg{}
	})
	return tea.Sequence(cmds...)
}

func (m *Model) setLine(s string) {
	m.input = []rune(s)
	m.cursor = len(m.input)
	m.compOff = false
	m.refreshCompletions()
}

func (m *Model) key(k tea.KeyMsg) tea.Cmd {
	// Alt+1..5 fills the input with a numbered suggestion; it never executes.
	if k.Alt && k.Type == tea.KeyRunes && len(k.Runes) == 1 && k.Runes[0] >= '1' && k.Runes[0] <= '9' {
		if i := int(k.Runes[0] - '1'); i < len(m.next) {
			m.setLine(m.next[i].Text)
		}
		return nil
	}
	switch k.Type {
	case tea.KeyEnter:
		return m.submit()
	case tea.KeyCtrlC:
		m.setLine("")
		m.histIdx = -1
		return nil
	case tea.KeyCtrlD:
		if len(m.input) == 0 {
			m.quitting = true
			return tea.Quit
		}
		if m.cursor < len(m.input) {
			m.input = append(m.input[:m.cursor], m.input[m.cursor+1:]...)
			m.refreshCompletions()
		}
		return nil
	case tea.KeyCtrlL:
		return tea.ClearScreen
	case tea.KeyTab:
		m.acceptCompletion()
		return nil
	case tea.KeyEsc:
		m.comp, m.compOff = nil, true
		return nil
	case tea.KeyUp:
		if len(m.comp) > 0 {
			m.compSel = (m.compSel + len(m.comp) - 1) % len(m.comp)
		} else {
			m.historyPrev()
		}
		return nil
	case tea.KeyDown:
		if len(m.comp) > 0 {
			m.compSel = (m.compSel + 1) % len(m.comp)
		} else {
			m.historyNext()
		}
		return nil
	case tea.KeyLeft, tea.KeyCtrlB:
		if m.cursor > 0 {
			m.cursor--
		}
		m.refreshCompletions()
		return nil
	case tea.KeyRight, tea.KeyCtrlF:
		if m.cursor == len(m.input) && len(m.comp) > 0 {
			m.acceptCompletion()
		} else if m.cursor < len(m.input) {
			m.cursor++
			m.refreshCompletions()
		}
		return nil
	case tea.KeyHome, tea.KeyCtrlA:
		m.cursor = 0
		m.refreshCompletions()
		return nil
	case tea.KeyEnd, tea.KeyCtrlE:
		if m.cursor == len(m.input) && len(m.comp) > 0 {
			m.acceptCompletion()
			return nil
		}
		m.cursor = len(m.input)
		m.refreshCompletions()
		return nil
	case tea.KeyBackspace:
		if m.cursor > 0 {
			m.input = append(m.input[:m.cursor-1], m.input[m.cursor:]...)
			m.cursor--
			m.compOff = false
			m.refreshCompletions()
		}
		return nil
	case tea.KeyDelete:
		if m.cursor < len(m.input) {
			m.input = append(m.input[:m.cursor], m.input[m.cursor+1:]...)
			m.refreshCompletions()
		}
		return nil
	case tea.KeyCtrlU:
		m.input = append([]rune(nil), m.input[m.cursor:]...)
		m.cursor = 0
		m.refreshCompletions()
		return nil
	case tea.KeyCtrlW:
		i := m.cursor
		for i > 0 && m.input[i-1] == ' ' {
			i--
		}
		for i > 0 && m.input[i-1] != ' ' {
			i--
		}
		m.input = append(m.input[:i], m.input[m.cursor:]...)
		m.cursor = i
		m.refreshCompletions()
		return nil
	case tea.KeySpace:
		m.insert([]rune{' '})
		return nil
	case tea.KeyRunes:
		if k.Alt {
			return nil
		}
		m.insert(k.Runes)
		return nil
	}
	return nil
}

func (m *Model) insert(r []rune) {
	if hasControl(r) {
		r = sanitizeRunes(r)
	}
	rest := append([]rune(nil), m.input[m.cursor:]...)
	m.input = append(append(m.input[:m.cursor], r...), rest...)
	m.cursor += len(r)
	m.compOff = false
	m.histIdx = -1
	m.refreshCompletions()
}

// hasControl reports whether r contains control characters (pasted text).
func hasControl(r []rune) bool {
	for _, c := range r {
		if c < 0x20 || c == 0x7f {
			return true
		}
	}
	return false
}

// sanitizeRunes turns pasted newlines/tabs into spaces and drops other controls.
func sanitizeRunes(r []rune) []rune {
	out := r[:0]
	for _, c := range r {
		switch {
		case c == '\n' || c == '\r' || c == '\t':
			out = append(out, ' ')
		case c < 0x20 || c == 0x7f:
		default:
			out = append(out, c)
		}
	}
	return out
}

func (m *Model) historyPrev() {
	lines := m.s.Lines()
	if len(lines) == 0 {
		return
	}
	if m.histIdx == -1 {
		m.draft = string(m.input)
		m.histIdx = len(lines)
	}
	if m.histIdx > 0 {
		m.histIdx--
	}
	m.input = []rune(lines[m.histIdx])
	m.cursor = len(m.input)
	m.comp = nil
}

func (m *Model) historyNext() {
	if m.histIdx == -1 {
		return
	}
	lines := m.s.Lines()
	m.histIdx++
	if m.histIdx >= len(lines) {
		m.histIdx = -1
		m.input = []rune(m.draft)
	} else {
		m.input = []rune(lines[m.histIdx])
	}
	m.cursor = len(m.input)
	m.comp = nil
}

// submit runs exactly the current input line.
func (m *Model) submit() tea.Cmd {
	line := string(m.input)
	m.input, m.cursor, m.histIdx, m.comp = nil, 0, -1, nil
	r := RouteLine(line, m.s.ActivePlugins())
	echo := tea.Println(m.promptText() + line)
	switch r.Kind {
	case RouteEmpty:
		return echo
	case RouteBuiltin:
		m.s.Remember(r.Line)
		switch r.Builtin {
		case "exit", "quit":
			m.quitting = true
			return tea.Sequence(echo, tea.Quit)
		case "clear":
			return tea.ClearScreen
		case "help":
			return tea.Sequence(echo, tea.Println(strings.TrimRight(HelpText, "\n")))
		case "cd":
			if err := m.s.ChangeDir(r.Args); err != nil {
				return tea.Sequence(echo, tea.Println(errStyle.Render(err.Error())))
			}
			return echo
		}
		return echo
	}
	m.s.Remember(r.Line)
	m.running = true
	m.next = nil
	m.seq++ // drop in-flight suggestion results
	return tea.Sequence(echo, m.exec(r, m.s.WorkDir()))
}

func (m *Model) promptText() string {
	return promptStyle.Render("mcli "+shortDir(m.s.WorkDir(), m.s.Home())) + " ❯ "
}

func shortDir(dir, home string) string {
	if home != "" && (dir == home || len(dir) > len(home) && dir[:len(home)+1] == home+string(os.PathSeparator)) {
		return "~" + dir[len(home):]
	}
	return dir
}
