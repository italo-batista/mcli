package defaultmodel

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/italo-batista/mcli/internal/core"
)

// maxFillsPerTemplate bounds how many entity fillings a diagnostic template produces
// (one per failing entity) so a single template cannot flood the panel.
const maxFillsPerTemplate = 3

// fillPenalty lowers each additional filling of the same template so the panel mixes
// different diagnostics (logs, describe, …) instead of one template for every entity.
const fillPenalty = 0.3

// Next implements core.RecommenderStrategy: it ranks next-command suggestions after
// the last command, using only templates of active plugins.
func (m *Model) Next(ctx context.Context, s core.SessionView, limit int) []core.Suggestion {
	start := time.Now()
	out := m.next(ctx, s, limit)
	m.metrics.Record("recommender", "next", Name, "ok", time.Since(start))
	return out
}

func (m *Model) next(ctx context.Context, s core.SessionView, limit int) []core.Suggestion {
	if limit <= 0 {
		return nil
	}
	last, hasLast := s.Last()
	boosted := map[string]core.Signal{}
	for _, sg := range s.Signals() {
		for _, b := range sg.Boost {
			if _, ok := boosted[sg.Plugin+"\x00"+b]; !ok {
				boosted[sg.Plugin+"\x00"+b] = sg
			}
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	var cands []core.Suggestion
	for _, p := range s.ActivePlugins() {
		if ctx.Err() != nil {
			break
		}
		pr := m.priorsFor(p)
		prev, exit := "", core.ExitOK
		if hasLast && last.Plugin == p.Name() {
			prev, exit = last.Parsed.Signature, last.ExitClass
		}
		f := &filler{m: m, s: s, plugin: p.Name(), last: last, hasLast: hasLast}
		for i, t := range p.Catalog().Templates() {
			base := m.baseScore(pr, prev, exit, t.Signature)
			sg, isBoosted := boosted[p.Name()+"\x00"+t.Text]
			for j, fill := range f.fill(t) {
				score := base + floorScore - 0.0001*float64(i) - fillPenalty*float64(j)
				reason := ""
				if prev != "" && base > 0 {
					reason = fmt.Sprintf("common after `%s`", prev)
				} else if base > 0 {
					reason = "frequently used"
				}
				if isBoosted {
					score += signalBoost
					reason = "suggested after " + strings.ReplaceAll(sg.Name, "_", " ")
				}
				if t.HasTag("diagnostic") {
					if fill.failing != nil {
						boost := failingBoost
						if hasLast && last.Plugin != "" && last.Plugin != p.Name() {
							boost *= otherPluginMult // keep the panel about the tool in use
						}
						score += boost
						reason = failingReason(*fill.failing)
					}
					if hasLast && last.Plugin == p.Name() && last.ExitClass == core.ExitErr {
						score += errDiagBoost
					}
				}
				if t.HasTag("destructive") {
					score *= destructiveMult
				}
				if hasLast && strings.TrimSpace(fill.text) == strings.TrimSpace(last.Line) {
					continue // never suggest exactly what just ran
				}
				cands = append(cands, core.Suggestion{
					Text: fill.text, Display: fill.text, Template: t.Text, Signature: t.Signature,
					Score: score, Reason: reason, Kind: core.SuggestNext, Plugin: p.Name(),
				})
			}
		}
	}
	return rank(cands, limit)
}

// rank sorts by score (stable on ties), removes duplicate texts and truncates.
func rank(c []core.Suggestion, limit int) []core.Suggestion {
	sort.SliceStable(c, func(i, j int) bool { return c[i].Score > c[j].Score })
	seen := map[string]bool{}
	out := make([]core.Suggestion, 0, limit)
	for _, x := range c {
		if seen[x.Text] {
			continue
		}
		seen[x.Text] = true
		out = append(out, x)
		if len(out) == limit {
			break
		}
	}
	return out
}

// filler resolves template slots with real entities.
type filler struct {
	m       *Model
	s       core.SessionView
	plugin  string
	last    core.ExecutedCommand
	hasLast bool
}

type filled struct {
	text    string
	failing *core.Entity
}

// scope returns the namespace to use for scoped lookups: explicit -n of the last
// command of this plugin, else the active namespace, else "default".
func (f *filler) scope() string {
	if f.hasLast && f.last.Plugin == f.plugin && f.last.Parsed.Namespace != "" {
		return f.last.Parsed.Namespace
	}
	if ns := f.s.ActiveScope(f.plugin); ns != "" {
		return ns
	}
	return "default"
}

// fill returns the fillings of t; nil when a required entity is unavailable.
// Diagnostic templates yield one filling per failing entity (up to maxFillsPerTemplate).
func (f *filler) fill(t core.Template) []filled {
	if len(t.Slots) == 0 {
		return []filled{{text: t.Text}}
	}
	scope := f.scope()
	var primary core.EntityKind
	for _, k := range t.Slots {
		if k != core.KindNamespace {
			primary = k
			break
		}
	}
	if primary == "" { // only {namespace}
		return []filled{{text: replaceSlot(t.Text, core.KindNamespace, scope)}}
	}
	ents := f.ranked(primary, scope)
	if len(ents) == 0 {
		return nil
	}
	n := 1
	if t.HasTag("diagnostic") {
		failing := 0
		for _, e := range ents {
			if e.Failing {
				failing++
			}
		}
		n = min(max(failing, 1), maxFillsPerTemplate)
	}
	var out []filled
	for i := 0; i < n && i < len(ents); i++ {
		e := ents[i]
		text := t.Text
		for _, k := range t.Slots {
			switch k {
			case primary:
				text = replaceSlot(text, k, e.Name)
			case core.KindNamespace:
				ns := e.Scope
				if ns == "" {
					ns = scope
				}
				text = replaceSlot(text, k, ns)
			default:
				others := f.ranked(k, scope)
				if len(others) == 0 {
					return out
				}
				text = replaceSlot(text, k, others[0].Name)
			}
		}
		fl := filled{text: text}
		if e.Failing {
			e := e
			fl.failing = &e
		}
		out = append(out, fl)
	}
	return out
}

// ranked returns cached entities of kind ordered failing first, then most recently
// used (profile recency or the last command's arguments), then as reported.
func (f *filler) ranked(kind core.EntityKind, scope string) []core.Entity {
	snap := f.s.Entities(f.plugin, kind, scope)
	ents := append([]core.Entity(nil), snap.Entities...)
	inLast := map[string]bool{}
	if f.hasLast && f.last.Plugin == f.plugin {
		for _, a := range f.last.Parsed.Args {
			inLast[a] = true
		}
	}
	rec := func(e core.Entity) int64 {
		if inLast[e.Name] {
			return 1 << 62
		}
		return f.m.prof.EntityRecency[recencyKey(f.plugin, kind, e.Name)]
	}
	sort.SliceStable(ents, func(i, j int) bool {
		if ents[i].Failing != ents[j].Failing {
			return ents[i].Failing
		}
		return rec(ents[i]) > rec(ents[j])
	})
	return ents
}

func replaceSlot(text string, k core.EntityKind, v string) string {
	return strings.ReplaceAll(text, "{"+string(k)+"}", v)
}

// failingReason explains why an entity is considered failing.
func failingReason(e core.Entity) string {
	state := e.State
	for _, k := range []string{"terminated", "phase", "status"} {
		if state == "" {
			state = e.Attrs[k]
		}
	}
	if state == "" {
		return fmt.Sprintf("%s %s is failing", e.Kind, e.Name)
	}
	return fmt.Sprintf("%s %s is in %s", e.Kind, e.Name, state)
}
