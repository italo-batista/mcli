// Package core holds the domain types and the mandatory extension contracts of mcli
// (CLIPlugin, EntityProbe, Runner, RecommenderStrategy, MetricsProvider, SessionView).
//
// The core never contains knowledge about a specific target tool or ranking algorithm:
// tool knowledge comes from declarative plugin packages (internal/plugin) and ranking
// lives behind RecommenderStrategy implementations (internal/recommender).
package core

import "time"

// EntityKind names a kind of live object exposed by a target tool, e.g. "container",
// "image", "pod", "namespace" or "context". Kinds are declared by plugins.
type EntityKind string

// Well-known entity kinds shared by the official plugins.
const (
	KindNamespace EntityKind = "namespace"
	KindContext   EntityKind = "context"
)

// Entity is a live object discovered by an EntityProbe.
type Entity struct {
	Plugin  string            // plugin that discovered the entity
	Kind    EntityKind        // declared kind
	Name    string            // object name (unique within Kind+Scope)
	Scope   string            // namespace for namespaced kinds, empty otherwise
	State   string            // raw status reported by the tool
	Failing bool              // true when a plugin failure rule matched
	Attrs   map[string]string // additional extracted fields
	SeenAt  time.Time         // when the entity was observed
}

// EntitySnapshot is what the entity cache returns: data plus freshness information.
// It is returned without blocking, even when the data is stale or absent.
type EntitySnapshot struct {
	Entities  []Entity
	FetchedAt time.Time
	Stale     bool  // TTL elapsed (data may be outdated)
	Err       error // last refresh error, typically a *ProbeError
}

// ExitClass groups exit statuses for the transition model.
type ExitClass string

// Exit classes.
const (
	ExitOK  ExitClass = "ok"
	ExitErr ExitClass = "err"
)

// ClassOf returns the ExitClass of an exit code.
func ClassOf(code int) ExitClass {
	if code == 0 {
		return ExitOK
	}
	return ExitErr
}

// ParsedCommand is a typed command line interpreted against a plugin catalog.
type ParsedCommand struct {
	Plugin    string            // plugin name
	Argv      []string          // full argv including the binary
	Path      []string          // matched command path, e.g. ["get"] or ["compose","up"]
	Signature string            // model key, e.g. "kubectl get pods"
	Flags     map[string]string // flag name (long form) -> value ("" for boolean flags)
	Args      []string          // positional arguments after the command path
	Namespace string            // namespace given explicitly in the line (e.g. -n shop)
}

// ExecutedCommand is a finished command in the interactive session.
type ExecutedCommand struct {
	Line       string        // sanitized command line
	Plugin     string        // empty for passthrough commands
	Parsed     ParsedCommand // zero value for passthrough commands
	ExitCode   int
	ExitClass  ExitClass
	Duration   time.Duration
	OutputTail []byte // last bytes of output; in memory only, never persisted
	StartedAt  time.Time
}

// Signal is a context or error hint extracted from a finished command, e.g.
// "not_found" from "Error from server (NotFound)". Boost lists template texts to favour.
type Signal struct {
	Plugin string
	Name   string
	Boost  []string
}

// SuggestionKind distinguishes post-command suggestions from completions.
type SuggestionKind string

// Suggestion kinds.
const (
	SuggestNext       SuggestionKind = "next"
	SuggestCompletion SuggestionKind = "completion"
)

// Suggestion is a ranked candidate shown to the user. Accepting it only fills the input line.
type Suggestion struct {
	Text      string // full text that replaces Replace in the input (completion) or the line (next)
	Display   string // short label for the dropdown (defaults to Text)
	Template  string // originating template text, if any
	Signature string
	Score     float64
	Reason    string // short human explanation, e.g. "pod api-1 is in CrashLoopBackOff"
	Kind      SuggestionKind
	Replace   [2]int // byte range [start,end) of the input replaced by Text (completions)
	Plugin    string
}

// Expectation describes what the user is about to type at the cursor.
type Expectation string

// Expectations computed by the catalog walker.
const (
	ExpectCommand    Expectation = "command"    // the tool name itself
	ExpectSubcommand Expectation = "subcommand" // a (sub)command of the tool
	ExpectFlag       Expectation = "flag"       // a flag name
	ExpectFlagValue  Expectation = "flag_value" // value of the previous flag
	ExpectArg        Expectation = "arg"        // a positional argument
)

// CompletionRequest is the input for RecommenderStrategy.Complete.
type CompletionRequest struct {
	Line      string
	Cursor    int // byte offset of the cursor in Line
	Plugin    string
	Parsed    ParsedCommand
	Expect    Expectation
	ValueKind EntityKind // entity kind expected by the flag value/argument, if any
	Enum      []string   // allowed literal values, if any
	Prefix    string     // partial token under the cursor
	TokenFrom int        // byte offset where the partial token starts
	Session   SessionView
}

// CommandEvent is fed to RecommenderStrategy.Observe after a plugin command finishes.
type CommandEvent struct {
	Plugin        string
	PrevSignature string
	PrevExitClass ExitClass
	Signature     string
	ExitClass     ExitClass
	EntityRefs    []EntityRef
	At            time.Time
}

// EntityRef references an entity used in a command (for recency ranking).
type EntityRef struct {
	Kind EntityKind
	Name string
}

// MetricsQuery is reserved for the future MetricsProvider (in-terminal resource charts).
type MetricsQuery struct {
	Resource string // e.g. "pods", "memory", "cpu"
	Scope    string // namespace or "" for all
}

// MetricSeries is a reserved result type for MetricsProvider.
type MetricSeries struct {
	Name   string
	Labels map[string]string
	Points []float64
}

// Priors is cold-start knowledge derived offline from public command data.
// Keys are signatures; transition keys are "<prev signature>|<exit class>".
type Priors struct {
	Unigrams    map[string]float64
	Transitions map[string]map[string]float64
}

// TransitionKey builds the key used in Priors.Transitions and user profiles.
func TransitionKey(prevSignature string, exit ExitClass) string {
	return prevSignature + "|" + string(exit)
}
