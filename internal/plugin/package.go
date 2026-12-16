// Package plugin decodes and validates declarative plugin packages and exposes them
// as core.CLIPlugin. Packages are pure data: no code shipped by the registry is ever
// executed. Probes may only run the plugin's own binary with declared arguments.
package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"

	"golang.org/x/mod/semver"

	"github.com/italo-batista/mcli/internal/plugin/catalog"
	"github.com/italo-batista/mcli/internal/plugin/jsonpath"
)

// APIVersion is the plugin_api_version supported by this binary.
const APIVersion = 1

// MaxPatternLen bounds regular expressions found in packages.
const MaxPatternLen = 512

var (
	nameRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	binaryRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	kindRe   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
)

// Package is a decoded plugin package (data-model.md PluginPackage).
type Package struct {
	PluginAPIVersion int              `json:"plugin_api_version"`
	Name             string           `json:"name"`
	Version          string           `json:"version"`
	Description      string           `json:"description"`
	Binary           string           `json:"binary"`
	Catalog          catalog.Def      `json:"catalog"`
	Probes           []ProbeDef       `json:"probes,omitempty"`
	ContextProbes    []ProbeDef       `json:"context_probes,omitempty"`
	ProbeErrors      []ProbeErrorDef  `json:"probe_errors,omitempty"`
	FailureRules     []FailureRule    `json:"failure_rules,omitempty"`
	ErrorExtractors  []ErrorExtractor `json:"error_extractors,omitempty"`
	Priors           *Priors          `json:"priors,omitempty"`
}

// ProbeDef declares how to discover entities of one kind.
type ProbeDef struct {
	Kind         string            `json:"kind"`
	Scoped       bool              `json:"scoped,omitempty"`
	DefaultScope string            `json:"default_scope,omitempty"`
	Argv         []string          `json:"argv"`
	Format       string            `json:"format"` // json | jsonl | lines
	Items        string            `json:"items,omitempty"`
	Fields       map[string]string `json:"fields,omitempty"`
	Regex        string            `json:"regex,omitempty"` // for format "lines"
}

// ProbeErrorDef classifies probe failures from stderr (e.g. daemon unreachable).
type ProbeErrorDef struct {
	Class   string `json:"class"` // unreachable | permission | binary_missing | failed
	Pattern string `json:"pattern"`
}

// FailureRule marks entities as failing when a field matches.
type FailureRule struct {
	Kind    string   `json:"kind"`
	Field   string   `json:"field"`
	Op      string   `json:"op"` // equals | in | matches
	Values  []string `json:"values,omitempty"`
	Pattern string   `json:"pattern,omitempty"`
}

// ErrorExtractor turns command output into a signal that boosts templates.
type ErrorExtractor struct {
	Signal  string   `json:"signal"`
	Pattern string   `json:"pattern"`
	Boost   []string `json:"boost,omitempty"`
}

// Priors is the cold-start transition table produced by training/.
type Priors struct {
	SchemaVersion int                           `json:"schema_version"`
	Source        map[string]string             `json:"source,omitempty"`
	Unigrams      map[string]float64            `json:"unigrams,omitempty"`
	Transitions   map[string]map[string]float64 `json:"transitions,omitempty"`
}

// Decode strictly decodes a package (unknown fields rejected) and validates it.
func Decode(b []byte) (*Package, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var p Package
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("decode plugin package: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("decode plugin package: trailing data")
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

// DeclaredKinds returns entity kinds declared by probes plus namespace and context.
func (p *Package) DeclaredKinds() map[string]bool {
	k := map[string]bool{"namespace": true, "context": true}
	for _, pr := range p.Probes {
		k[pr.Kind] = true
	}
	return k
}

// Validate enforces the semantic rules of contracts/plugin-package.md.
func (p *Package) Validate() error {
	if p.PluginAPIVersion != APIVersion {
		return &IncompatibleError{Got: p.PluginAPIVersion, Want: APIVersion}
	}
	if !nameRe.MatchString(p.Name) {
		return fmt.Errorf("invalid plugin name %q", p.Name)
	}
	if !semver.IsValid(vprefix(p.Version)) {
		return fmt.Errorf("invalid plugin version %q (semver required)", p.Version)
	}
	if len(p.Description) > 200 {
		return fmt.Errorf("description longer than 200 characters")
	}
	if !binaryRe.MatchString(p.Binary) {
		return fmt.Errorf("invalid binary name %q", p.Binary)
	}
	for _, list := range [][]ProbeDef{p.Probes, p.ContextProbes} {
		for _, pr := range list {
			if err := pr.validate(p.Binary); err != nil {
				return err
			}
		}
	}
	for _, pe := range p.ProbeErrors {
		switch pe.Class {
		case "unreachable", "permission", "binary_missing", "failed":
		default:
			return fmt.Errorf("probe_errors: unknown class %q", pe.Class)
		}
		if err := checkPattern(pe.Pattern); err != nil {
			return fmt.Errorf("probe_errors: %w", err)
		}
	}
	kinds := p.DeclaredKinds()
	for _, r := range p.FailureRules {
		if !kinds[r.Kind] {
			return fmt.Errorf("failure rule for undeclared kind %q", r.Kind)
		}
		switch r.Op {
		case "equals", "in":
			if len(r.Values) == 0 {
				return fmt.Errorf("failure rule %s.%s: values required", r.Kind, r.Field)
			}
		case "matches":
			if err := checkPattern(r.Pattern); err != nil {
				return fmt.Errorf("failure rule %s.%s: %w", r.Kind, r.Field, err)
			}
		default:
			return fmt.Errorf("failure rule %s.%s: unknown op %q", r.Kind, r.Field, r.Op)
		}
	}
	for _, e := range p.ErrorExtractors {
		if e.Signal == "" {
			return fmt.Errorf("error extractor without signal")
		}
		if err := checkPattern(e.Pattern); err != nil {
			return fmt.Errorf("error extractor %s: %w", e.Signal, err)
		}
	}
	if err := p.Catalog.Validate(p.Binary, kinds); err != nil {
		return fmt.Errorf("catalog: %w", err)
	}
	return nil
}

func (pr ProbeDef) validate(binary string) error {
	if !kindRe.MatchString(pr.Kind) {
		return fmt.Errorf("probe: invalid kind %q", pr.Kind)
	}
	if len(pr.Argv) == 0 || pr.Argv[0] != binary {
		return fmt.Errorf("probe %s: argv[0] must be %q", pr.Kind, binary)
	}
	for _, a := range pr.Argv[1:] {
		if a != "{scope}" && bytes.Contains([]byte(a), []byte("{scope}")) {
			return fmt.Errorf("probe %s: {scope} must be a whole argument", pr.Kind)
		}
	}
	switch pr.Format {
	case "json", "jsonl":
		if _, err := jsonpath.Compile(pr.Items); err != nil {
			return fmt.Errorf("probe %s: %w", pr.Kind, err)
		}
		if _, ok := pr.Fields["name"]; !ok {
			return fmt.Errorf("probe %s: fields.name is required", pr.Kind)
		}
		for k, f := range pr.Fields {
			if _, err := jsonpath.Compile(f); err != nil {
				return fmt.Errorf("probe %s field %s: %w", pr.Kind, k, err)
			}
		}
	case "lines":
		if err := checkPattern(pr.Regex); err != nil {
			return fmt.Errorf("probe %s: %w", pr.Kind, err)
		}
		re := regexp.MustCompile(pr.Regex)
		if re.SubexpIndex("name") < 0 {
			return fmt.Errorf("probe %s: regex needs a (?P<name>...) group", pr.Kind)
		}
	default:
		return fmt.Errorf("probe %s: unknown format %q", pr.Kind, pr.Format)
	}
	return nil
}

func checkPattern(p string) error {
	if p == "" {
		return fmt.Errorf("empty pattern")
	}
	if len(p) > MaxPatternLen {
		return fmt.Errorf("pattern longer than %d characters", MaxPatternLen)
	}
	if _, err := regexp.Compile(p); err != nil {
		return fmt.Errorf("invalid RE2 pattern: %w", err)
	}
	return nil
}

func vprefix(v string) string {
	if len(v) > 0 && v[0] != 'v' {
		return "v" + v
	}
	return v
}

// IncompatibleError reports an unsupported plugin_api_version.
type IncompatibleError struct{ Got, Want int }

func (e *IncompatibleError) Error() string {
	return fmt.Sprintf("plugin_api_version %d is not supported (this mcli supports %d)", e.Got, e.Want)
}
