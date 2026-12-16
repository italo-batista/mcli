package defaultmodel

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin/catalog"
)

// minSearchPrefix is the shortest partial word that triggers BM25 template search when
// no literal candidate matches the prefix (e.g. "docker remove" → "docker rm …").
const minSearchPrefix = 3

// Complete implements core.RecommenderStrategy. It never performs I/O: entities come
// from the non-blocking cache through the SessionView.
func (m *Model) Complete(ctx context.Context, req core.CompletionRequest, limit int) []core.Suggestion {
	start := time.Now()
	out := m.complete(req, limit)
	m.metrics.Record("recommender", "complete", Name, "ok", time.Since(start))
	return out
}

func (m *Model) complete(req core.CompletionRequest, limit int) []core.Suggestion {
	if limit <= 0 || req.Session == nil {
		return nil
	}
	plugins := req.Session.ActivePlugins()
	an, ok := catalog.Analyze(req.Line, req.Cursor, plugins)
	if !ok {
		return nil
	}
	r, cc := an.Request, an.Context
	mk := func(value, reason string, score float64) core.Suggestion {
		return core.Suggestion{Text: value, Display: value, Score: score, Reason: reason,
			Kind: core.SuggestCompletion, Replace: [2]int{r.TokenFrom, r.Cursor}, Plugin: r.Plugin}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	var out []core.Suggestion
	switch cc.Expect {
	case core.ExpectCommand:
		for i, c := range cc.Candidates {
			if strings.HasPrefix(c.Value, r.Prefix) && c.Value != r.Prefix {
				out = append(out, mk(c.Value, c.Description, 1-0.01*float64(i)))
			}
		}
	case core.ExpectSubcommand, core.ExpectArg, core.ExpectFlagValue:
		prefix := an.Plugin.Binary() + " " + strings.Join(cc.Path, " ")
		prefix = strings.TrimSpace(prefix)
		pr := m.priorsFor(an.Plugin)
		prev, exit := m.prevOf(req.Session, an.Plugin.Name())
		for i, c := range cc.Candidates {
			if !hasPrefixFold(c.Value, r.Prefix) || c.Value == r.Prefix {
				continue
			}
			score := 1 - 0.001*float64(i)
			if cc.Expect == core.ExpectSubcommand {
				score += m.prefixScore(pr, prev, exit, prefix+" "+c.Value)
			}
			out = append(out, mk(c.Value, c.Description, score))
		}
		if cc.ValueKind != "" {
			out = append(out, m.entityCompletions(req.Session, an, mk)...)
		}
		if len(out) == 0 && len(r.Prefix) >= minSearchPrefix {
			out = m.searchTemplates(req.Session, an, limit)
		}
	case core.ExpectFlag:
		for i, c := range cc.Candidates {
			if strings.HasPrefix(c.Value, r.Prefix) && c.Value != r.Prefix {
				out = append(out, mk(c.Value, c.Description, 1-0.001*float64(i)))
			}
		}
	}
	return rank(out, limit)
}

func hasPrefixFold(s, prefix string) bool {
	return strings.HasPrefix(s, prefix) || strings.HasPrefix(strings.ToLower(s), strings.ToLower(prefix))
}

// prevOf returns the previous signature/exit class for transition context.
func (m *Model) prevOf(s core.SessionView, plugin string) (string, core.ExitClass) {
	if last, ok := s.Last(); ok && last.Plugin == plugin {
		return last.Parsed.Signature, last.ExitClass
	}
	return "", core.ExitOK
}

// prefixScore sums the model probability of every signature that starts with sigPrefix,
// so "kubectl get" inherits the mass of "kubectl get pods", "kubectl get events", …
func (m *Model) prefixScore(pr *dist, prev string, exit core.ExitClass, sigPrefix string) float64 {
	seen := map[string]bool{}
	var s float64
	consider := func(sig string) {
		if seen[sig] || (sig != sigPrefix && !strings.HasPrefix(sig, sigPrefix+" ")) {
			return
		}
		seen[sig] = true
		s += m.baseScore(pr, prev, exit, sig)
	}
	for sig := range pr.uni {
		consider(sig)
	}
	for sig := range m.prof.Unigrams {
		consider(sig)
	}
	return s
}

// entityCompletions offers live entities of the expected kind, most recently used first,
// then failing ones, then in discovery order.
func (m *Model) entityCompletions(s core.SessionView, an catalog.Analysis, mk func(string, string, float64) core.Suggestion) []core.Suggestion {
	r, cc := an.Request, an.Context
	plugin := an.Plugin.Name()
	scope := ""
	if cc.ValueKind != core.KindNamespace && cc.ValueKind != core.KindContext {
		scope = cc.Namespace
		if scope == "" {
			scope = r.Parsed.Namespace
		}
		if scope == "" {
			scope = s.ActiveScope(plugin)
		}
		if scope == "" {
			scope = "default"
		}
	}
	ents := s.Entities(plugin, cc.ValueKind, scope).Entities
	type ranked struct {
		e   core.Entity
		rec int64
		i   int
	}
	var list []ranked
	for i, e := range ents {
		if !hasPrefixFold(e.Name, r.Prefix) || e.Name == r.Prefix {
			continue
		}
		list = append(list, ranked{e, m.prof.EntityRecency[recencyKey(plugin, cc.ValueKind, e.Name)], i})
	}
	sort.SliceStable(list, func(a, b int) bool {
		if list[a].rec != list[b].rec {
			return list[a].rec > list[b].rec
		}
		return list[a].e.Failing && !list[b].e.Failing
	})
	out := make([]core.Suggestion, 0, len(list))
	for i, x := range list {
		reason := string(x.e.Kind)
		if x.e.State != "" {
			reason += " · " + x.e.State
		}
		out = append(out, mk(x.e.Name, reason, 2-0.001*float64(i))) // live entities beat literals
	}
	return out
}

// searchTemplates runs BM25 over the plugin's templates (text + description) with the
// words typed after the binary, offering whole filled templates.
func (m *Model) searchTemplates(s core.SessionView, an catalog.Analysis, limit int) []core.Suggestion {
	r := an.Request
	idx := m.indexFor(an.Plugin)
	toks := catalog.Tokenize(r.Line[:r.Cursor])
	if len(toks) < 2 {
		return nil
	}
	query := r.Line[toks[1].Start:r.Cursor]
	byText := map[string]core.Template{}
	for _, t := range an.Plugin.Catalog().Templates() {
		byText[t.Text] = t
	}
	f := &filler{m: m, s: s, plugin: an.Plugin.Name()}
	f.last, f.hasLast = s.Last()
	var out []core.Suggestion
	for _, h := range idx.Search(query, limit*2) {
		t := byText[h.ID]
		if t.HasTag("destructive") {
			continue
		}
		fills := f.fill(t)
		if len(fills) == 0 {
			continue
		}
		text := fills[0].text
		out = append(out, core.Suggestion{Text: text, Display: text, Template: t.Text, Signature: t.Signature,
			Score: h.Score, Reason: t.Description, Kind: core.SuggestCompletion,
			Replace: [2]int{0, r.Cursor}, Plugin: an.Plugin.Name()})
	}
	return out
}

// indexFor returns the cached BM25 index of a plugin's templates. m.mu must be held.
func (m *Model) indexFor(p core.CLIPlugin) *BM25 {
	k := p.Name() + "@" + p.Version()
	if x, ok := m.indexes[k]; ok {
		return x
	}
	x := NewBM25()
	for _, t := range p.Catalog().Templates() {
		x.Add(t.Text, t.Text+" "+t.Description)
	}
	m.indexes[k] = x
	return x
}
