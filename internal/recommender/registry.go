// Package recommender holds the registry of RecommenderStrategy implementations.
// The rest of mcli only talks to strategies through core.RecommenderStrategy and
// selects one by name (config key recommender.model). v1 registers exactly one
// strategy, "default"; new models are added by registering new factories.
package recommender

import (
	"fmt"
	"sort"
	"sync"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/telemetry"
)

// Deps are the dependencies handed to strategy factories.
type Deps struct {
	Plugins     []core.CLIPlugin
	ProfilePath string // local personalization file (profile.json)
	Metrics     *telemetry.Registry
}

// Factory builds a strategy.
type Factory func(Deps) (core.RecommenderStrategy, error)

var (
	mu        sync.RWMutex
	factories = map[string]Factory{}
)

// Register adds a strategy factory under name. It panics on duplicates.
func Register(name string, f Factory) {
	mu.Lock()
	defer mu.Unlock()
	if _, dup := factories[name]; dup {
		panic("recommender: duplicate strategy " + name)
	}
	factories[name] = f
}

// Has reports whether name is registered.
func Has(name string) bool {
	mu.RLock()
	defer mu.RUnlock()
	_, ok := factories[name]
	return ok
}

// Names lists registered strategies, sorted.
func Names() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(factories))
	for n := range factories {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// New builds the strategy registered under name.
func New(name string, d Deps) (core.RecommenderStrategy, error) {
	mu.RLock()
	f, ok := factories[name]
	mu.RUnlock()
	if !ok {
		return nil, core.NewUserError(core.ExitCodeUsage, fmt.Sprintf("unknown recommendation model %q", name), "",
			fmt.Sprintf("available models: %v (set with `mcli config set recommender.model <name>`)", Names()), nil)
	}
	if d.Metrics == nil {
		d.Metrics = telemetry.Default
	}
	return f(d)
}
