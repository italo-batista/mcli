package testutil

import (
	"github.com/italo-batista/mcli/internal/core"
)

// FakeSession is an in-memory core.SessionView for strategy tests.
type FakeSession struct {
	Dir      string
	LastCmd  *core.ExecutedCommand
	Sigs     []core.Signal
	Plugins  []core.CLIPlugin
	Scopes   map[string]string                            // plugin -> active namespace
	Ents     map[string]map[core.EntityKind][]core.Entity // plugin -> kind -> entities (all scopes)
	EntCalls int
}

// WorkDir implements core.SessionView.
func (f *FakeSession) WorkDir() string { return f.Dir }

// Last implements core.SessionView.
func (f *FakeSession) Last() (core.ExecutedCommand, bool) {
	if f.LastCmd == nil {
		return core.ExecutedCommand{}, false
	}
	return *f.LastCmd, true
}

// Signals implements core.SessionView.
func (f *FakeSession) Signals() []core.Signal { return f.Sigs }

// ActivePlugins implements core.SessionView.
func (f *FakeSession) ActivePlugins() []core.CLIPlugin { return f.Plugins }

// ActiveScope implements core.SessionView.
func (f *FakeSession) ActiveScope(plugin string) string { return f.Scopes[plugin] }

// Entities implements core.SessionView. Unscoped entities (Scope "") match any scope.
func (f *FakeSession) Entities(plugin string, kind core.EntityKind, scope string) core.EntitySnapshot {
	f.EntCalls++
	var out []core.Entity
	for _, e := range f.Ents[plugin][kind] {
		if e.Scope == "" || scope == "" || e.Scope == scope {
			out = append(out, e)
		}
	}
	return core.EntitySnapshot{Entities: out}
}

// AddEntities registers entities for a plugin.
func (f *FakeSession) AddEntities(plugin string, ents ...core.Entity) {
	if f.Ents == nil {
		f.Ents = map[string]map[core.EntityKind][]core.Entity{}
	}
	if f.Ents[plugin] == nil {
		f.Ents[plugin] = map[core.EntityKind][]core.Entity{}
	}
	for _, e := range ents {
		e.Plugin = plugin
		f.Ents[plugin][e.Kind] = append(f.Ents[plugin][e.Kind], e)
	}
}
