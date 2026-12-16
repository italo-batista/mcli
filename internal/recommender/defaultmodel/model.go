// Package defaultmodel implements the v1 "default" RecommenderStrategy: a light hybrid
// model that combines
//
//   - contextual Markov transitions (previous signature + exit class → next signature),
//     smoothed between cold-start priors shipped in plugin packages and the user's local
//     counts (personalization weight grows with evidence),
//   - unigram backoff when the context is unknown,
//   - deterministic boosts for failing entities (diagnostic templates) and for error
//     signals extracted from the last command output,
//   - entity slot filling (failing first, then most recently used).
//
// It is pure Go, runs entirely locally and never calls an LLM or the network.
package defaultmodel

import (
	"errors"
	"sync"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/recommender"
	"github.com/italo-batista/mcli/internal/telemetry"
)

// Name is the registry name of this strategy.
const Name = "default"

func init() {
	recommender.Register(Name, func(d recommender.Deps) (core.RecommenderStrategy, error) {
		return New(d)
	})
}

// Tuning constants (documented in research.md, R7).
const (
	transWeight     = 0.75 // weight of the contextual transition term
	uniWeight       = 0.25 // weight of the unigram term
	otherExitWeight = 0.5  // backoff weight when only the other exit class has data
	userEvidenceK   = 5.0  // user counts needed for 50% personalization weight
	signalBoost     = 1.0  // template boosted by an error/context signal
	failingBoost    = 0.8  // diagnostic template filled with a failing entity
	errDiagBoost    = 0.2  // diagnostic template after a failed command
	destructiveMult = 0.5  // destructive templates are never favoured
	floorScore      = 0.01 // every template stays rankable
	otherPluginMult = 0.25 // failing-entity boost for a plugin other than the last command's
)

// Model is the "default" strategy. It is safe for concurrent use.
type Model struct {
	metrics     *telemetry.Registry
	profilePath string

	mu      sync.Mutex
	prof    *Profile         // everything known (disk + this session)
	pending *Profile         // this session's changes not yet flushed
	priors  map[string]*dist // plugin name@version -> normalized priors
	indexes map[string]*BM25 // plugin name@version -> template search index
	now     func() time.Time
	warning error // non-fatal load problem (corrupt profile), reported once
}

// New builds the model, loading the local profile when a path is configured.
func New(d recommender.Deps) (*Model, error) {
	m := &Model{metrics: d.Metrics, profilePath: d.ProfilePath, prof: NewProfile(), pending: NewProfile(),
		priors: map[string]*dist{}, indexes: map[string]*BM25{}, now: time.Now}
	if m.metrics == nil {
		m.metrics = telemetry.Default
	}
	if d.ProfilePath != "" {
		p, err := LoadProfile(d.ProfilePath)
		if err != nil && !errors.Is(err, ErrCorruptProfile) {
			return nil, err
		}
		m.prof, m.warning = p, err
	}
	return m, nil
}

// Warning returns a non-fatal problem found while loading the profile, if any.
func (m *Model) Warning() error { return m.warning }

// Name implements core.RecommenderStrategy.
func (m *Model) Name() string { return Name }

// dist is a probability view over counts: unigrams and per-context transitions.
type dist struct {
	uni      map[string]float64
	uniTotal float64
	trans    map[string]map[string]float64
	transTot map[string]float64
}

func newDist(uni map[string]float64, trans map[string]map[string]float64) *dist {
	d := &dist{uni: uni, trans: trans, transTot: map[string]float64{}}
	for _, v := range uni {
		d.uniTotal += v
	}
	for k, row := range trans {
		var t float64
		for _, v := range row {
			t += v
		}
		d.transTot[k] = t
	}
	return d
}

func (d *dist) pUni(sig string) (p, n float64) {
	if d == nil || d.uniTotal == 0 {
		return 0, 0
	}
	return d.uni[sig] / d.uniTotal, d.uniTotal
}

func (d *dist) pTrans(key, sig string) (p, n float64) {
	if d == nil {
		return 0, 0
	}
	t := d.transTot[key]
	if t == 0 {
		return 0, 0
	}
	return d.trans[key][sig] / t, t
}

// priorsFor returns the cached normalized priors of a plugin. m.mu must be held.
func (m *Model) priorsFor(p core.CLIPlugin) *dist {
	k := p.Name() + "@" + p.Version()
	if d, ok := m.priors[k]; ok {
		return d
	}
	pr := p.Priors()
	d := newDist(pr.Unigrams, pr.Transitions)
	m.priors[k] = d
	return d
}

// blend mixes prior and user probabilities; the user weight grows with user evidence.
func blend(prior, user, userN float64) float64 {
	w := userN / (userN + userEvidenceK)
	return (1-w)*prior + w*user
}

// baseScore is the smoothed transition + unigram score of sig after (prev, exit).
// m.mu must be held.
func (m *Model) baseScore(pr *dist, prev string, exit core.ExitClass, sig string) float64 {
	user := m.prof.dist()
	uniP, _ := pr.pUni(sig)
	uniU, nU := user.pUni(sig)
	uni := blend(uniP, uniU, nU)
	if prev == "" {
		return uni
	}
	trans := m.transScore(pr, user, core.TransitionKey(prev, exit), sig)
	if trans == 0 {
		other := core.ExitOK
		if exit == core.ExitOK {
			other = core.ExitErr
		}
		trans = otherExitWeight * m.transScore(pr, user, core.TransitionKey(prev, other), sig)
	}
	return transWeight*trans + uniWeight*uni
}

func (m *Model) transScore(pr, user *dist, key, sig string) float64 {
	tp, nP := pr.pTrans(key, sig)
	tu, nU := user.pTrans(key, sig)
	if nP == 0 && nU == 0 {
		return 0
	}
	if nP == 0 {
		return tu * nU / (nU + userEvidenceK) // only user evidence: trust it gradually
	}
	return blend(tp, tu, nU)
}

// Observe implements core.RecommenderStrategy: it updates local personalization.
func (m *Model) Observe(ev core.CommandEvent) {
	if ev.Signature == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	at := ev.At
	if at.IsZero() {
		at = m.now()
	}
	m.prof.add(ev, at)
	m.pending.add(ev, at)
}

// Flush implements core.RecommenderStrategy: it persists the profile if it changed.
func (m *Model) Flush() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending.empty() || m.profilePath == "" {
		return nil
	}
	merged, err := MergeIntoFile(m.profilePath, m.pending)
	if err != nil {
		return err
	}
	m.prof, m.pending = merged, NewProfile()
	return nil
}
