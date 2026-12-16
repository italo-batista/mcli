package shell

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"sync"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/entities"
	"github.com/italo-batista/mcli/internal/history"
)

// RefreshBudget bounds how long the session waits for entity probes after a command
// finished before computing suggestions (SC-003: suggestions within 300 ms).
const RefreshBudget = 200 * time.Millisecond

// Options configures a Session.
type Options struct {
	Dir      string
	Home     string
	Plugins  []core.CLIPlugin
	Entities *entities.Manager
	Strategy core.RecommenderStrategy
	History  *history.Store // nil when history.enabled is false
	Limit    int            // suggestions.max
	Logger   *slog.Logger
}

// Session is the state of one interactive session. It implements core.SessionView and
// is safe for concurrent use (the UI goroutine and background refreshes).
type Session struct {
	opts Options
	id   string

	mu      sync.RWMutex
	dir     string
	prevDir string
	plugins []core.CLIPlugin
	last    *core.ExecutedCommand // last plugin command
	signals []core.Signal
	lines   []string // input history of this session (↑/↓)
}

var _ core.SessionView = (*Session)(nil)

// NewSession creates a session.
func NewSession(o Options) *Session {
	if o.Limit <= 0 || o.Limit > 5 {
		o.Limit = 5
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return &Session{opts: o, id: "s-" + hex.EncodeToString(b), dir: o.Dir, plugins: o.Plugins}
}

// ID returns the session identifier used in history and logs.
func (s *Session) ID() string { return s.id }

// Limit returns the number of suggestions to show.
func (s *Session) Limit() int { return s.opts.Limit }

// WorkDir implements core.SessionView.
func (s *Session) WorkDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.dir
}

// Home returns the user's home directory.
func (s *Session) Home() string { return s.opts.Home }

// ChangeDir runs the cd built-in.
func (s *Session) ChangeDir(args []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := ResolveCD(args, s.dir, s.prevDir, s.opts.Home)
	if err != nil {
		return err
	}
	s.prevDir, s.dir = s.dir, d
	return nil
}

// Last implements core.SessionView.
func (s *Session) Last() (core.ExecutedCommand, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.last == nil {
		return core.ExecutedCommand{}, false
	}
	return *s.last, true
}

// Signals implements core.SessionView.
func (s *Session) Signals() []core.Signal {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]core.Signal(nil), s.signals...)
}

// ActivePlugins implements core.SessionView.
func (s *Session) ActivePlugins() []core.CLIPlugin {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]core.CLIPlugin(nil), s.plugins...)
}

// SetPlugins replaces the active plugins (after add/remove/update in another process).
func (s *Session) SetPlugins(p []core.CLIPlugin) {
	s.mu.Lock()
	s.plugins = p
	if s.last != nil && !hasPlugin(p, s.last.Plugin) {
		s.last, s.signals = nil, nil
	}
	s.mu.Unlock()
	if s.opts.Entities != nil {
		s.opts.Entities.SetPlugins(p)
	}
}

func hasPlugin(ps []core.CLIPlugin, name string) bool {
	for _, p := range ps {
		if p.Name() == name {
			return true
		}
	}
	return false
}

// ActiveScope implements core.SessionView.
func (s *Session) ActiveScope(plugin string) string {
	if s.opts.Entities == nil {
		return ""
	}
	return s.opts.Entities.ActiveScope(plugin)
}

// Entities implements core.SessionView. It never blocks.
func (s *Session) Entities(plugin string, kind core.EntityKind, scope string) core.EntitySnapshot {
	if s.opts.Entities == nil {
		return core.EntitySnapshot{}
	}
	return s.opts.Entities.Get(plugin, kind, scope)
}

// Lines returns the input history of this session, oldest first.
func (s *Session) Lines() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]string(nil), s.lines...)
}

// Warmup starts background discovery for every plugin (non-blocking).
func (s *Session) Warmup() {
	if s.opts.Entities == nil {
		return
	}
	for _, p := range s.ActivePlugins() {
		s.opts.Entities.Refresh(p.Name(), s.opts.Entities.ActiveScope(p.Name()))
	}
}

// Remember adds an input line to the session history (for ↑/↓), skipping repeats.
func (s *Session) Remember(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.lines); line != "" && (n == 0 || s.lines[n-1] != line) {
		s.lines = append(s.lines, line)
	}
}

// Finish records a finished command: it updates session state, extracts signals,
// feeds the recommender, appends sanitized history and refreshes the plugin's
// entities within RefreshBudget. It must not be called on the UI goroutine.
func (s *Session) Finish(ctx context.Context, r Route, exitCode int, dur time.Duration, tail []byte, started time.Time) {
	ec := core.ExecutedCommand{
		Line: history.Sanitize(r.Line), ExitCode: exitCode, ExitClass: core.ClassOf(exitCode),
		Duration: dur, OutputTail: tail, StartedAt: started,
	}
	if r.Kind == RoutePlugin && r.Plugin != nil {
		ec.Plugin, ec.Parsed = r.Plugin.Name(), r.Parsed
	}
	if s.opts.History != nil {
		if err := s.opts.History.Append(history.Record{TS: started, Session: s.id, Line: r.Line, Plugin: ec.Plugin,
			Signature: ec.Parsed.Signature, ExitClass: string(ec.ExitClass), DurationMS: dur.Milliseconds()}); err != nil {
			s.opts.Logger.Warn("history append failed", "err", err)
		}
	}
	if ec.Plugin == "" {
		return // passthrough commands never feed the model
	}

	s.mu.Lock()
	prev := s.last
	s.last = &ec
	s.signals = r.Plugin.ExtractSignals(ec)
	s.mu.Unlock()

	if s.opts.Entities != nil {
		scopes := []string{s.opts.Entities.ActiveScope(ec.Plugin)}
		if ec.Parsed.Namespace != "" {
			scopes = append([]string{ec.Parsed.Namespace}, scopes...)
		}
		s.opts.Entities.RefreshWait(ctx, ec.Plugin, scopes, RefreshBudget)
	}

	if s.opts.Strategy != nil && ec.Parsed.Signature != "" {
		ev := core.CommandEvent{Plugin: ec.Plugin, Signature: ec.Parsed.Signature, ExitClass: ec.ExitClass,
			EntityRefs: s.entityRefs(r.Plugin, ec.Parsed), At: started}
		if prev != nil && prev.Plugin == ec.Plugin {
			ev.PrevSignature, ev.PrevExitClass = prev.Parsed.Signature, prev.ExitClass
		}
		s.opts.Strategy.Observe(ev)
	}
}

// entityRefs maps positional arguments of a command to known cached entities.
func (s *Session) entityRefs(p core.CLIPlugin, pc core.ParsedCommand) []core.EntityRef {
	if len(pc.Args) == 0 || s.opts.Entities == nil {
		return nil
	}
	scope := pc.Namespace
	if scope == "" {
		scope = s.ActiveScope(p.Name())
	}
	var refs []core.EntityRef
	for _, pr := range p.Probes() {
		snap := s.Entities(p.Name(), pr.Kind(), scope)
		for _, e := range snap.Entities {
			for _, a := range pc.Args {
				if a == e.Name {
					refs = append(refs, core.EntityRef{Kind: e.Kind, Name: e.Name})
				}
			}
		}
	}
	return refs
}

// Suggest ranks next-command suggestions for the current state.
func (s *Session) Suggest(ctx context.Context) []core.Suggestion {
	if s.opts.Strategy == nil {
		return nil
	}
	return s.opts.Strategy.Next(ctx, s, s.opts.Limit)
}

// Complete ranks completions for the current input (non-blocking).
func (s *Session) Complete(ctx context.Context, req core.CompletionRequest) []core.Suggestion {
	if s.opts.Strategy == nil {
		return nil
	}
	req.Session = s
	return s.opts.Strategy.Complete(ctx, req, s.opts.Limit)
}

// Notices returns entity discovery notices for the UI (nil without an entity manager).
func (s *Session) Notices() <-chan entities.Notice {
	if s.opts.Entities == nil {
		return nil
	}
	return s.opts.Entities.Notices()
}

// Close flushes personalization and stops background work.
func (s *Session) Close() {
	if s.opts.Strategy != nil {
		if err := s.opts.Strategy.Flush(); err != nil {
			s.opts.Logger.Warn("profile flush failed", "err", err)
		}
	}
	if s.opts.Entities != nil {
		s.opts.Entities.Close()
	}
}
