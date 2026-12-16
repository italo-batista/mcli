package shell

import (
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/italo-batista/mcli/internal/core"
)

// ReloadInterval is how often an idle session checks whether plugins changed.
const ReloadInterval = 2 * time.Second

// Reloader detects changes of the installed plugin state (installed.json written by
// `mcli add/remove/update` in another terminal) and reloads the active plugins, so
// changes take effect in running sessions without a restart.
type Reloader struct {
	Path string                  // installed.json
	Load func() []core.CLIPlugin // verified loader

	mu   sync.Mutex
	mod  time.Time
	size int64
	seen bool
}

func (r *Reloader) stat() (time.Time, int64) {
	st, err := os.Stat(r.Path)
	if err != nil {
		return time.Time{}, -1
	}
	return st.ModTime(), st.Size()
}

// Prime records the current state without reloading.
func (r *Reloader) Prime() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mod, r.size = r.stat()
	r.seen = true
}

// Check returns the reloaded plugins when the state file changed since the last check.
func (r *Reloader) Check() ([]core.CLIPlugin, bool) {
	if r == nil || r.Load == nil {
		return nil, false
	}
	r.mu.Lock()
	mod, size := r.stat()
	changed := r.seen && (!mod.Equal(r.mod) || size != r.size)
	r.mod, r.size, r.seen = mod, size, true
	r.mu.Unlock()
	if !changed {
		return nil, false
	}
	return r.Load(), true
}

type reloadTickMsg struct{}

type reloadedMsg struct{ plugins []core.CLIPlugin }

func (m *Model) reloadTick() tea.Cmd {
	if m.reloader == nil {
		return nil
	}
	return tea.Tick(ReloadInterval, func(time.Time) tea.Msg { return reloadTickMsg{} })
}

// checkReload runs off the UI goroutine (it stats a file and may load plugins).
func (m *Model) checkReload() tea.Cmd {
	r := m.reloader
	return func() tea.Msg {
		if ps, ok := r.Check(); ok {
			return reloadedMsg{ps}
		}
		return nil
	}
}

func (m *Model) applyReload(ps []core.CLIPlugin) tea.Cmd {
	m.s.SetPlugins(ps)
	m.s.Warmup()
	names := make([]string, 0, len(ps))
	for _, p := range ps {
		names = append(names, p.Name()+" "+p.Version())
	}
	sort.Strings(names)
	msg := "plugins reloaded: none active"
	if len(names) > 0 {
		msg = "plugins reloaded: " + strings.Join(names, ", ")
	}
	m.refreshCompletions()
	return tea.Batch(tea.Println(dimStyle.Render(msg)), m.suggest())
}
