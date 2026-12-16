package defaultmodel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/paths"
)

// MaxRecency caps the number of entity recency entries kept in the profile.
const MaxRecency = 2000

// Profile is the local personalization state (data/profile.json). It never leaves the
// machine and only contains command signatures (no arguments) and entity names.
type Profile struct {
	SchemaVersion int                           `json:"schema_version"`
	Model         string                        `json:"model"`
	Transitions   map[string]map[string]float64 `json:"transitions"`
	Unigrams      map[string]float64            `json:"unigrams"`
	EntityRecency map[string]int64              `json:"entity_recency"`
	UpdatedAt     time.Time                     `json:"updated_at"`

	cache *dist
}

// NewProfile returns an empty profile.
func NewProfile() *Profile {
	return &Profile{SchemaVersion: 1, Model: Name, Transitions: map[string]map[string]float64{},
		Unigrams: map[string]float64{}, EntityRecency: map[string]int64{}}
}

func recencyKey(plugin string, kind core.EntityKind, name string) string {
	return plugin + "/" + string(kind) + "/" + name
}

func (p *Profile) add(ev core.CommandEvent, at time.Time) {
	p.Unigrams[ev.Signature]++
	if ev.PrevSignature != "" {
		k := core.TransitionKey(ev.PrevSignature, ev.PrevExitClass)
		if p.Transitions[k] == nil {
			p.Transitions[k] = map[string]float64{}
		}
		p.Transitions[k][ev.Signature]++
	}
	for _, r := range ev.EntityRefs {
		p.EntityRecency[recencyKey(ev.Plugin, r.Kind, r.Name)] = at.Unix()
	}
	p.UpdatedAt = at
	p.cache = nil
	if len(p.EntityRecency) > MaxRecency+MaxRecency/10 { // amortized cap in long sessions
		p.capRecency()
	}
}

// merge adds the counts of o into p; recency takes the max.
func (p *Profile) merge(o *Profile) {
	for k, v := range o.Unigrams {
		p.Unigrams[k] += v
	}
	for k, row := range o.Transitions {
		if p.Transitions[k] == nil {
			p.Transitions[k] = map[string]float64{}
		}
		for s, v := range row {
			p.Transitions[k][s] += v
		}
	}
	for k, v := range o.EntityRecency {
		if v > p.EntityRecency[k] {
			p.EntityRecency[k] = v
		}
	}
	if o.UpdatedAt.After(p.UpdatedAt) {
		p.UpdatedAt = o.UpdatedAt
	}
	p.capRecency()
	p.cache = nil
}

func (p *Profile) capRecency() {
	if len(p.EntityRecency) <= MaxRecency {
		return
	}
	type kv struct {
		k string
		v int64
	}
	all := make([]kv, 0, len(p.EntityRecency))
	for k, v := range p.EntityRecency {
		all = append(all, kv{k, v})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].v != all[j].v {
			return all[i].v > all[j].v
		}
		return all[i].k < all[j].k
	})
	for _, e := range all[MaxRecency:] {
		delete(p.EntityRecency, e.k)
	}
}

func (p *Profile) dist() *dist {
	if p.cache == nil {
		p.cache = newDist(p.Unigrams, p.Transitions)
	}
	return p.cache
}

func (p *Profile) empty() bool {
	return len(p.Unigrams) == 0 && len(p.Transitions) == 0 && len(p.EntityRecency) == 0
}

func (p *Profile) normalize() {
	if p.Transitions == nil {
		p.Transitions = map[string]map[string]float64{}
	}
	if p.Unigrams == nil {
		p.Unigrams = map[string]float64{}
	}
	if p.EntityRecency == nil {
		p.EntityRecency = map[string]int64{}
	}
	p.SchemaVersion, p.Model = 1, Name
}

// ErrCorruptProfile is wrapped by LoadProfile when profile.json cannot be decoded.
var ErrCorruptProfile = errors.New("corrupt profile")

// LoadProfile reads a profile; a missing file yields an empty profile. A corrupt file is
// moved aside to profile.json.corrupt and an empty profile is returned together with an
// error wrapping ErrCorruptProfile, so callers can warn and continue.
func LoadProfile(path string) (*Profile, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return NewProfile(), nil
	}
	if err != nil {
		return NewProfile(), fmt.Errorf("read %s: %w", path, err)
	}
	p := NewProfile()
	if err := json.Unmarshal(b, p); err != nil {
		_ = os.Rename(path, path+".corrupt")
		return NewProfile(), fmt.Errorf("%w %s (moved to %s.corrupt; personalization restarts): %v", ErrCorruptProfile, path, path, err)
	}
	p.normalize()
	return p, nil
}

// SaveProfile writes a profile atomically (0600).
func SaveProfile(path string, p *Profile) error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return paths.WriteFileAtomic(path, append(b, '\n'))
}

// MergeIntoFile adds delta into the profile stored at path under an exclusive lock on the
// profile directory (concurrent sessions never lose counts) and returns the merged result.
func MergeIntoFile(path string, delta *Profile) (*Profile, error) {
	l, err := paths.Lock(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = l.Unlock() }()
	disk, err := LoadProfile(path)
	if err != nil && !errors.Is(err, ErrCorruptProfile) {
		return nil, err
	}
	disk.merge(delta)
	if err := SaveProfile(path, disk); err != nil {
		return nil, err
	}
	return disk, nil
}

// ClearProfile removes all personalization (used by `mcli history clear`).
func ClearProfile(path string) error {
	l, err := paths.Lock(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = l.Unlock() }()
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
