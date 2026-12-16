package core

import "context"

// CLIPlugin exposes everything mcli knows about one target tool. In v1 the only
// implementation is backed by a declarative plugin package (internal/plugin); no
// plugin ever executes code shipped by the registry.
type CLIPlugin interface {
	// Name is the plugin identifier, e.g. "docker".
	Name() string
	// Version is the semver of the installed package.
	Version() string
	// Binary is the target executable looked up on PATH.
	Binary() string
	// Catalog returns the command catalog (commands, flags, args, templates).
	Catalog() Catalog
	// Probes returns entity discovery probes.
	Probes() []EntityProbe
	// ContextProbes returns probes for the active context/namespace (kind "context").
	ContextProbes() []EntityProbe
	// Classify interprets argv (argv[0] is the binary) against the catalog.
	// ok is false when argv does not belong to this plugin.
	Classify(argv []string) (cmd ParsedCommand, ok bool)
	// ExtractSignals inspects a finished command (exit code + output tail) and
	// returns error/context signals. It is a pure function without I/O.
	ExtractSignals(cmd ExecutedCommand) []Signal
	// Priors returns the cold-start transition knowledge bundled with the package.
	Priors() Priors
	// Metrics returns the optional MetricsProvider; (nil, false) in v1.
	Metrics() (MetricsProvider, bool)
}

// Catalog is the read-only view of a plugin's command catalog used by strategies.
// Implementations live in internal/plugin/catalog.
type Catalog interface {
	// Templates lists suggestion templates such as "docker logs {container}".
	Templates() []Template
	// Complete computes what is expected at the end of the given tokens.
	// tokens excludes the binary; trailingSpace tells whether the last token is complete.
	Complete(tokens []string, trailingSpace bool) CompletionContext
	// Signature computes the model key of argv (argv[0] is the binary).
	Signature(argv []string) string
}

// Template is a command pattern with entity slots, e.g. "kubectl logs {pod} -n {namespace}".
type Template struct {
	Text        string
	Signature   string
	Tags        []string // "diagnostic", "destructive", "interactive"
	Description string
	Slots       []EntityKind
}

// HasTag reports whether the template carries tag t.
func (t Template) HasTag(tag string) bool {
	for _, x := range t.Tags {
		if x == tag {
			return true
		}
	}
	return false
}

// CompletionContext describes the completion position computed by a Catalog.
type CompletionContext struct {
	Expect     Expectation
	ValueKind  EntityKind
	Enum       []string
	Candidates []Candidate // literal candidates (subcommands, flags, enum values)
	Path       []string    // matched command path so far
	Namespace  string      // namespace typed with -n/--namespace, if any
}

// Candidate is a literal completion candidate with a description.
type Candidate struct {
	Value       string
	Description string
}

// EntityProbe discovers live entities of one kind by invoking the plugin's own binary.
type EntityProbe interface {
	// Kind is the entity kind produced by this probe.
	Kind() EntityKind
	// Scoped reports whether results depend on a namespace scope.
	Scoped() bool
	// Discover runs the probe. It MUST honour ctx cancellation and deadline and
	// return a *ProbeError on failure.
	Discover(ctx context.Context, scope string) ([]Entity, error)
}

// Runner is the port used to run target binaries; tests replace it with fakes.
type Runner interface {
	// Run executes argv without a shell and returns stdout and stderr. It MUST respect ctx.
	Run(ctx context.Context, argv []string) (stdout, stderr []byte, err error)
	// LookPath resolves a binary on PATH.
	LookPath(bin string) (string, error)
}

// RecommenderStrategy is the single entry point for ranking suggestions. Strategies are
// registered by name (internal/recommender) and selected by the recommender.model setting.
type RecommenderStrategy interface {
	// Name is the registry name, e.g. "default".
	Name() string
	// Next ranks next-command suggestions after a command finished.
	Next(ctx context.Context, s SessionView, limit int) []Suggestion
	// Complete ranks completions for the current input. It MUST NOT block on I/O.
	Complete(ctx context.Context, req CompletionRequest, limit int) []Suggestion
	// Observe updates local personalization with an executed plugin command.
	Observe(ev CommandEvent)
	// Flush persists pending personalization state.
	Flush() error
}

// MetricsProvider is reserved for future in-terminal resource charts (v3). There is no
// implementation in v1; plugins report (nil, false) from CLIPlugin.Metrics.
type MetricsProvider interface {
	Series(ctx context.Context, q MetricsQuery) ([]MetricSeries, error)
}

// SessionView is the read-only view of the interactive session given to strategies.
type SessionView interface {
	// WorkDir is the session working directory.
	WorkDir() string
	// Last returns the last executed plugin command, if any.
	Last() (ExecutedCommand, bool)
	// Signals returns signals extracted from the last command.
	Signals() []Signal
	// ActivePlugins lists installed and active plugins.
	ActivePlugins() []CLIPlugin
	// ActiveScope returns the active namespace of a plugin (e.g. current kube namespace).
	ActiveScope(plugin string) string
	// Entities returns cached entities without blocking.
	Entities(plugin string, kind EntityKind, scope string) EntitySnapshot
}
