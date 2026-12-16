package shell

import (
	"context"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/history"
)

// FlushInterval is how often personalization is persisted during a session (it is
// also flushed when the session ends).
const FlushInterval = 30 * time.Second

// recordHistory appends the sanitized line to the local history when enabled
// (history.enabled). Passthrough commands are recorded without a plugin/signature.
func (s *Session) recordHistory(r Route, ec core.ExecutedCommand) {
	if s.opts.History == nil {
		return
	}
	if err := s.opts.History.Append(history.Record{TS: ec.StartedAt, Session: s.id, Line: r.Line, Plugin: ec.Plugin,
		Signature: ec.Parsed.Signature, ExitClass: string(ec.ExitClass), DurationMS: ec.Duration.Milliseconds()}); err != nil {
		s.opts.Logger.Warn("history append failed", "err", err)
	}
}

// learn feeds a finished plugin command to the recommender (local personalization).
// Passthrough commands never reach this point. Learning is part of history: with
// history.enabled=false nothing is learned either.
func (s *Session) learn(r Route, ec core.ExecutedCommand, prev *core.ExecutedCommand) {
	if s.opts.Strategy == nil || ec.Parsed.Signature == "" || s.opts.History == nil {
		return
	}
	ev := core.CommandEvent{Plugin: ec.Plugin, Signature: ec.Parsed.Signature, ExitClass: ec.ExitClass,
		EntityRefs: s.entityRefs(r.Plugin, ec.Parsed), At: ec.StartedAt}
	if prev != nil && prev.Plugin == ec.Plugin {
		ev.PrevSignature, ev.PrevExitClass = prev.Parsed.Signature, prev.ExitClass
	}
	s.opts.Strategy.Observe(ev)
}

// AutoFlush persists personalization every interval until ctx is done.
func (s *Session) AutoFlush(ctx context.Context, interval time.Duration) {
	if s.opts.Strategy == nil {
		return
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.opts.Strategy.Flush(); err != nil {
				s.opts.Logger.Warn("profile flush failed", "err", err)
			}
		}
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
