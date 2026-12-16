package plugin

import (
	"path/filepath"
	"regexp"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin/catalog"
)

// Plugin is the declarative implementation of core.CLIPlugin.
type Plugin struct {
	pkg       *Package
	cat       *catalog.Catalog
	probes    []core.EntityProbe
	ctxProbes []core.EntityProbe
	extract   []compiledExtractor
}

type compiledExtractor struct {
	signal string
	re     *regexp.Regexp
	boost  []string
}

var _ core.CLIPlugin = (*Plugin)(nil)

// Load decodes, validates and compiles a package into a CLIPlugin using runner for probes.
func Load(b []byte, runner core.Runner) (*Plugin, error) {
	pkg, err := Decode(b)
	if err != nil {
		return nil, err
	}
	return FromPackage(pkg, runner)
}

// FromPackage compiles an already validated package.
func FromPackage(pkg *Package, runner core.Runner) (*Plugin, error) {
	cat, err := catalog.New(pkg.Binary, pkg.Catalog)
	if err != nil {
		return nil, err
	}
	p := &Plugin{pkg: pkg, cat: cat}
	rulesByKind := map[string][]compiledRule{}
	for _, r := range pkg.FailureRules {
		cr := compiledRule{field: r.Field, op: r.Op, values: map[string]bool{}}
		for _, v := range r.Values {
			cr.values[v] = true
		}
		if r.Pattern != "" {
			cr.re = regexp.MustCompile(r.Pattern)
		}
		rulesByKind[r.Kind] = append(rulesByKind[r.Kind], cr)
	}
	var errs []compiledProbeError
	for _, e := range pkg.ProbeErrors {
		errs = append(errs, compiledProbeError{class: core.ProbeErrorClass(e.Class), re: regexp.MustCompile(e.Pattern)})
	}
	for _, d := range pkg.Probes {
		p.probes = append(p.probes, newProbe(pkg.Name, d, runner, rulesByKind[d.Kind], errs))
	}
	for _, d := range pkg.ContextProbes {
		p.ctxProbes = append(p.ctxProbes, newProbe(pkg.Name, d, runner, nil, errs))
	}
	for _, e := range pkg.ErrorExtractors {
		p.extract = append(p.extract, compiledExtractor{signal: e.Signal, re: regexp.MustCompile(e.Pattern), boost: e.Boost})
	}
	return p, nil
}

// Package returns the underlying package.
func (p *Plugin) Package() *Package { return p.pkg }

// Name implements core.CLIPlugin.
func (p *Plugin) Name() string { return p.pkg.Name }

// Version implements core.CLIPlugin.
func (p *Plugin) Version() string { return p.pkg.Version }

// Binary implements core.CLIPlugin.
func (p *Plugin) Binary() string { return p.pkg.Binary }

// Catalog implements core.CLIPlugin.
func (p *Plugin) Catalog() core.Catalog { return p.cat }

// Probes implements core.CLIPlugin.
func (p *Plugin) Probes() []core.EntityProbe { return p.probes }

// ContextProbes implements core.CLIPlugin.
func (p *Plugin) ContextProbes() []core.EntityProbe { return p.ctxProbes }

// Classify implements core.CLIPlugin.
func (p *Plugin) Classify(argv []string) (core.ParsedCommand, bool) {
	if len(argv) == 0 || filepath.Base(argv[0]) != p.pkg.Binary {
		return core.ParsedCommand{}, false
	}
	return p.cat.Parse(p.pkg.Name, argv), true
}

// ExtractSignals implements core.CLIPlugin.
func (p *Plugin) ExtractSignals(cmd core.ExecutedCommand) []core.Signal {
	var out []core.Signal
	for _, e := range p.extract {
		if e.re.Match(cmd.OutputTail) {
			out = append(out, core.Signal{Plugin: p.pkg.Name, Name: e.signal, Boost: e.boost})
		}
	}
	return out
}

// Priors implements core.CLIPlugin.
func (p *Plugin) Priors() core.Priors {
	if p.pkg.Priors == nil {
		return core.Priors{}
	}
	return core.Priors{Unigrams: p.pkg.Priors.Unigrams, Transitions: p.pkg.Priors.Transitions}
}

// Metrics implements core.CLIPlugin. No plugin provides metrics in v1.
func (p *Plugin) Metrics() (core.MetricsProvider, bool) { return nil, false }

// ProbeCommands lists the argv of every probe, shown to the user at install time.
func (p *Plugin) ProbeCommands() [][]string {
	var out [][]string
	for _, d := range append(append([]ProbeDef(nil), p.pkg.ContextProbes...), p.pkg.Probes...) {
		out = append(out, d.Argv)
	}
	return out
}
