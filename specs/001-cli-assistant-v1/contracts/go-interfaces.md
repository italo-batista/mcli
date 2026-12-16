# Contract: Core Go interfaces (`internal/core`)

These are the mandatory extension points (Constitution III). The session, CLI commands, and
recommender depend only on these interfaces; concrete types live in other packages.

```go
package core

// CLIPlugin exposes everything mcli knows about one target tool. v1 has a single
// implementation backed by a declarative PluginPackage (internal/plugin).
type CLIPlugin interface {
    Name() string                       // "docker"
    Version() string                    // semver of the package
    Binary() string                     // target executable looked up on PATH
    Catalog() *Catalog                  // commands, flags, args, templates
    Probes() []EntityProbe              // entity discovery
    ContextProbes() []EntityProbe       // active context/namespace (kind "context")
    // Classify parses a typed line into a catalog-aware command (signature, args, flags).
    Classify(argv []string) (ParsedCommand, bool)
    // ExtractSignals inspects a finished command's tail output + exit code and returns
    // error/context signals (e.g. "no_such_container"). Pure function, no I/O.
    ExtractSignals(cmd ExecutedCommand) []Signal
    // Metrics returns the optional MetricsProvider (nil, false in v1).
    Metrics() (MetricsProvider, bool)
}

// EntityProbe discovers live entities of one kind by invoking the plugin's own binary.
type EntityProbe interface {
    Kind() EntityKind
    Scoped() bool                       // true when results depend on a namespace scope
    // Discover MUST honour ctx cancellation/deadline and return a *ProbeError on failure.
    Discover(ctx context.Context, scope string) ([]Entity, error)
}

// Runner is the port used to run target binaries (fakeable in tests).
type Runner interface {
    // Run executes argv without a shell and returns stdout. It MUST respect ctx.
    Run(ctx context.Context, argv []string) (stdout []byte, stderr []byte, err error)
    LookPath(bin string) (string, error)
}

// RecommenderStrategy is the single entry point for ranking. Implementations are
// registered by name; the active one is chosen by config key recommender.model.
type RecommenderStrategy interface {
    Name() string
    // Next ranks next-command suggestions after a command finished.
    Next(ctx context.Context, s SessionView, limit int) []Suggestion
    // Complete ranks completions for the current input line. MUST NOT block on I/O.
    Complete(ctx context.Context, req CompletionRequest, limit int) []Suggestion
    // Observe updates local personalization with an executed command.
    Observe(ev CommandEvent)
    // Flush persists pending personalization state (called periodically and on exit).
    Flush() error
}

// MetricsProvider is reserved for v3 in-terminal resource charts. No v1 implementation.
type MetricsProvider interface {
    Series(ctx context.Context, q MetricsQuery) ([]MetricSeries, error)
}

// SessionView is the read-only view of the interactive session state given to strategies.
type SessionView interface {
    WorkDir() string
    Last() (ExecutedCommand, bool)
    ActivePlugins() []CLIPlugin
    ActiveScope(plugin string) string   // e.g. current kube namespace
    Entities(plugin string, kind EntityKind, scope string) EntitySnapshot // never blocks
}
```

Registry of strategies (`internal/recommender`):

```go
func Register(name string, factory func(deps Deps) (core.RecommenderStrategy, error))
func New(name string, deps Deps) (core.RecommenderStrategy, error) // error lists available names
func Names() []string                                              // v1: ["default"]
```

Invariants:
- No package other than `internal/plugin` knows the plugin package JSON shape.
- No package other than `internal/recommender/...` knows ranking formulas.
- `internal/shell` imports only `core`, `entities`, `recommender` (registry), `history`, `telemetry`.
