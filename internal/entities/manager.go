// Package entities keeps a short-lived, concurrent cache of live entities
// (containers, pods, namespaces, …) discovered by plugin probes. Reads never block:
// expired or missing data triggers an asynchronous refresh bounded by a timeout,
// and failures degrade gracefully into non-blocking notices for the session UI.
package entities

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/telemetry"
)

// activePrefix distinguishes context probes (active context/namespace) from
// regular probes of the same kind in cache keys.
const activePrefix = "@"

// Options configures a Manager.
type Options struct {
	TTL     time.Duration // cache lifetime (config cache.ttl)
	Timeout time.Duration // probe timeout (config probe.timeout)
	Now     func() time.Time
	Metrics *telemetry.Registry
}

// Notice is a non-blocking UI message about entity discovery for a plugin.
// Clear is true when a previously reported problem went away.
type Notice struct {
	Plugin string
	Text   string
	Clear  bool
}

type key struct {
	plugin string
	kind   core.EntityKind
	scope  string
}

type entry struct {
	ents       []core.Entity
	fetchedAt  time.Time // last successful refresh
	triedAt    time.Time // last refresh attempt (failures back off for one TTL)
	err        error
	refreshing bool
	done       chan struct{} // closed when the in-flight refresh finishes
}

// Manager is the entity cache. It is safe for concurrent use.
type Manager struct {
	opts    Options
	plugins map[string]core.CLIPlugin
	ctx     context.Context
	cancel  context.CancelFunc

	mu      sync.Mutex
	entries map[key]*entry
	failing map[string]bool // plugin -> a notice is currently shown
	wg      sync.WaitGroup
	notices chan Notice
}

// NewManager returns a manager for the given plugins.
func NewManager(plugins []core.CLIPlugin, o Options) *Manager {
	if o.TTL <= 0 {
		o.TTL = 5 * time.Second
	}
	if o.Timeout <= 0 {
		o.Timeout = 1500 * time.Millisecond
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Metrics == nil {
		o.Metrics = telemetry.Default
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{opts: o, plugins: map[string]core.CLIPlugin{}, ctx: ctx, cancel: cancel,
		entries: map[key]*entry{}, failing: map[string]bool{}, notices: make(chan Notice, 32)}
	for _, p := range plugins {
		m.plugins[p.Name()] = p
	}
	return m
}

// SetPlugins replaces the active plugin set (after add/remove in another process).
func (m *Manager) SetPlugins(plugins []core.CLIPlugin) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.plugins = map[string]core.CLIPlugin{}
	for _, p := range plugins {
		m.plugins[p.Name()] = p
	}
	for k := range m.entries {
		if _, ok := m.plugins[k.plugin]; !ok {
			delete(m.entries, k)
		}
	}
}

// Notices returns the channel of UI notices.
func (m *Manager) Notices() <-chan Notice { return m.notices }

// Close cancels in-flight refreshes and waits for them.
func (m *Manager) Close() {
	m.cancel()
	m.wg.Wait()
}

// Wait blocks until all in-flight refreshes finish (tests and shutdown).
func (m *Manager) Wait() { m.wg.Wait() }

func (m *Manager) probeFor(k key) core.EntityProbe {
	p, ok := m.plugins[k.plugin]
	if !ok {
		return nil
	}
	list, kind := p.Probes(), k.kind
	if len(kind) > 0 && kind[0] == activePrefix[0] {
		list, kind = p.ContextProbes(), kind[1:]
	}
	for _, pr := range list {
		if pr.Kind() == kind {
			return pr
		}
	}
	return nil
}

// Get returns cached entities without blocking. Missing or expired data triggers an
// asynchronous refresh (at most one in flight per key).
// Kinds produced only by context probes (e.g. "context") are served from them.
func (m *Manager) Get(plugin string, kind core.EntityKind, scope string) core.EntitySnapshot {
	k := key{plugin, kind, scope}
	m.mu.Lock()
	if m.probeFor(k) == nil && m.probeFor(key{plugin, core.EntityKind(activePrefix) + kind, ""}) != nil {
		k = key{plugin, core.EntityKind(activePrefix) + kind, ""}
	}
	m.mu.Unlock()
	return m.get(k)
}

func (m *Manager) get(k key) core.EntitySnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	pr := m.probeFor(k)
	if pr == nil {
		return core.EntitySnapshot{}
	}
	if !pr.Scoped() {
		k.scope = ""
	}
	e, ok := m.entries[k]
	if !ok {
		e = &entry{}
		m.entries[k] = e
	}
	now := m.opts.Now()
	stale := e.fetchedAt.IsZero() || now.Sub(e.fetchedAt) > m.opts.TTL
	if stale && (e.triedAt.IsZero() || now.Sub(e.triedAt) > m.opts.TTL) {
		m.startLocked(k, e, pr)
	}
	return core.EntitySnapshot{
		Entities:  append([]core.Entity(nil), e.ents...),
		FetchedAt: e.fetchedAt,
		Stale:     stale && !e.fetchedAt.IsZero(),
		Err:       e.err,
	}
}

// startLocked launches a refresh for k unless one is already running. m.mu must be held.
func (m *Manager) startLocked(k key, e *entry, pr core.EntityProbe) chan struct{} {
	if e.refreshing {
		return e.done
	}
	if m.ctx.Err() != nil {
		return nil
	}
	e.refreshing = true
	e.triedAt = m.opts.Now()
	e.done = make(chan struct{})
	done := e.done
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.refresh(k, pr)
		close(done)
	}()
	return done
}

func (m *Manager) refresh(k key, pr core.EntityProbe) {
	ctx, cancel := context.WithTimeout(m.ctx, m.opts.Timeout)
	defer cancel()
	start := time.Now()
	ents, err := pr.Discover(ctx, k.scope)
	status := "ok"
	if err != nil {
		status = "error"
		var pe *core.ProbeError
		if errors.As(err, &pe) {
			status = string(pe.Class)
		}
	}
	m.opts.Metrics.Record("entities", "probe", k.plugin+"/"+string(k.kind), status, time.Since(start))

	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[k]
	if !ok {
		return
	}
	e.refreshing = false
	if err != nil {
		e.err = err
		if m.ctx.Err() != nil {
			return
		}
		var pe *core.ProbeError
		if errors.As(err, &pe) && !m.failing[k.plugin] {
			m.failing[k.plugin] = true
			m.notify(Notice{Plugin: k.plugin, Text: pe.Notice()})
		}
		return
	}
	e.ents, e.err, e.fetchedAt = ents, nil, m.opts.Now()
	if m.failing[k.plugin] {
		m.failing[k.plugin] = false
		m.notify(Notice{Plugin: k.plugin, Clear: true})
	}
}

func (m *Manager) notify(n Notice) {
	select {
	case m.notices <- n:
	default: // never block on a slow UI
	}
}

// Refresh asynchronously refreshes every probe of plugin for the given scopes
// (scoped probes) — typically after a command of that plugin finished.
func (m *Manager) Refresh(plugin string, scopes ...string) {
	m.refreshAll(plugin, scopes)
}

func (m *Manager) refreshAll(plugin string, scopes []string) []chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.plugins[plugin]
	if !ok {
		return nil
	}
	var waits []chan struct{}
	start := func(k key, pr core.EntityProbe) {
		e, ok := m.entries[k]
		if !ok {
			e = &entry{}
			m.entries[k] = e
		}
		if d := m.startLocked(k, e, pr); d != nil {
			waits = append(waits, d)
		}
	}
	for _, pr := range p.ContextProbes() {
		start(key{plugin, core.EntityKind(activePrefix) + pr.Kind(), ""}, pr)
	}
	if len(scopes) == 0 {
		scopes = []string{""}
	}
	for _, pr := range p.Probes() {
		if !pr.Scoped() {
			start(key{plugin, pr.Kind(), ""}, pr)
			continue
		}
		seen := map[string]bool{}
		for _, s := range scopes {
			if !seen[s] {
				seen[s] = true
				start(key{plugin, pr.Kind(), s}, pr)
			}
		}
	}
	return waits
}

// RefreshWait refreshes plugin like Refresh but waits up to budget for the results.
// It is used right after a command finishes, never while the user is typing.
func (m *Manager) RefreshWait(ctx context.Context, plugin string, scopes []string, budget time.Duration) {
	waits := m.refreshAll(plugin, scopes)
	timer := time.NewTimer(budget)
	defer timer.Stop()
	for _, w := range waits {
		select {
		case <-w:
		case <-timer.C:
			return
		case <-ctx.Done():
			return
		}
	}
}

// ActiveScope returns the namespace of the plugin's active context, if known.
// It never blocks and triggers a refresh when the information is missing or old.
func (m *Manager) ActiveScope(plugin string) string {
	m.mu.Lock()
	p, ok := m.plugins[plugin]
	m.mu.Unlock()
	if !ok {
		return ""
	}
	for _, pr := range p.ContextProbes() {
		snap := m.get(key{plugin, core.EntityKind(activePrefix) + pr.Kind(), ""})
		for _, e := range snap.Entities {
			if ns := e.Attrs["namespace"]; ns != "" {
				return ns
			}
		}
	}
	return ""
}
