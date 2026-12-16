package plugin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin/jsonpath"
)

// MaxEntitiesPerProbe caps entities kept per probe run.
const MaxEntitiesPerProbe = 500

var scopeRe = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)

// genericProbeErrors apply after plugin-specific classifiers.
var genericProbeErrors = []compiledProbeError{
	{core.ProbeUnreachable, regexp.MustCompile(`(?i)connection refused|no such host|i/o timeout|network is unreachable`)},
	{core.ProbePermission, regexp.MustCompile(`(?i)permission denied|forbidden|unauthorized`)},
}

type compiledProbeError struct {
	class core.ProbeErrorClass
	re    *regexp.Regexp
}

type compiledRule struct {
	field  string
	op     string
	values map[string]bool
	re     *regexp.Regexp
}

// probe is the declarative implementation of core.EntityProbe.
type probe struct {
	plugin string
	def    ProbeDef
	runner core.Runner
	items  jsonpath.Path
	fields map[string]jsonpath.Path
	lineRe *regexp.Regexp
	rules  []compiledRule
	errs   []compiledProbeError
	now    func() time.Time
}

func newProbe(plugin string, def ProbeDef, runner core.Runner, rules []compiledRule, errs []compiledProbeError) *probe {
	p := &probe{plugin: plugin, def: def, runner: runner, rules: rules, errs: errs, now: time.Now,
		fields: map[string]jsonpath.Path{}}
	p.items, _ = jsonpath.Compile(def.Items)
	for k, f := range def.Fields {
		p.fields[k], _ = jsonpath.Compile(f)
	}
	if def.Regex != "" {
		p.lineRe = regexp.MustCompile(def.Regex)
	}
	return p
}

// Kind implements core.EntityProbe.
func (p *probe) Kind() core.EntityKind { return core.EntityKind(p.def.Kind) }

// Scoped implements core.EntityProbe.
func (p *probe) Scoped() bool { return p.def.Scoped }

// Discover implements core.EntityProbe.
func (p *probe) Discover(ctx context.Context, scope string) ([]core.Entity, error) {
	if scope == "" {
		scope = p.def.DefaultScope
	}
	argv := make([]string, len(p.def.Argv))
	for i, a := range p.def.Argv {
		if a == "{scope}" {
			if !scopeRe.MatchString(scope) {
				return nil, p.err(core.ProbeFailed, fmt.Sprintf("invalid scope %q", scope), nil)
			}
			a = scope
		}
		argv[i] = a
	}
	stdout, stderr, err := p.runner.Run(ctx, argv)
	if err != nil {
		return nil, p.classify(ctx, err, stderr)
	}
	ents, err := p.Parse(stdout)
	if err != nil {
		return nil, p.err(core.ProbeParseError, err.Error(), err)
	}
	return ents, nil
}

func (p *probe) err(class core.ProbeErrorClass, detail string, err error) *core.ProbeError {
	return &core.ProbeError{Plugin: p.plugin, Kind: p.Kind(), Class: class, Detail: detail, Err: err}
}

func (p *probe) classify(ctx context.Context, err error, stderr []byte) *core.ProbeError {
	if errors.Is(err, exec.ErrNotFound) {
		return p.err(core.ProbeBinaryMissing, err.Error(), err)
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return p.err(core.ProbeTimeout, "timed out", err)
	}
	if errors.Is(err, context.Canceled) {
		return p.err(core.ProbeFailed, "canceled", err)
	}
	msg := firstLine(stderr)
	for _, list := range [][]compiledProbeError{p.errs, genericProbeErrors} {
		for _, e := range list {
			if e.re.Match(stderr) {
				return p.err(e.class, msg, err)
			}
		}
	}
	if msg == "" {
		msg = err.Error()
	}
	return p.err(core.ProbeFailed, msg, err)
}

func firstLine(b []byte) string {
	s := strings.TrimSpace(string(b))
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 160 {
		s = s[:160] + "…"
	}
	return s
}

// Parse converts probe output into entities according to the probe definition.
func (p *probe) Parse(out []byte) ([]core.Entity, error) {
	var items []map[string][]string
	switch p.def.Format {
	case "json":
		var doc any
		if err := json.Unmarshal(out, &doc); err != nil {
			return nil, fmt.Errorf("invalid JSON: %w", err)
		}
		for _, it := range p.items.Eval(doc) {
			items = append(items, p.extract(it))
		}
	case "jsonl":
		sc := bufio.NewScanner(bytes.NewReader(out))
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) == 0 {
				continue
			}
			var doc any
			if err := json.Unmarshal(line, &doc); err != nil {
				return nil, fmt.Errorf("invalid JSON line: %w", err)
			}
			for _, it := range p.items.Eval(doc) {
				items = append(items, p.extract(it))
			}
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
	case "lines":
		names := p.lineRe.SubexpNames()
		for _, line := range strings.Split(string(out), "\n") {
			m := p.lineRe.FindStringSubmatch(strings.TrimRight(line, "\r"))
			if m == nil {
				continue
			}
			f := map[string][]string{}
			for i, n := range names {
				if n != "" && m[i] != "" {
					f[n] = []string{m[i]}
				}
			}
			items = append(items, f)
		}
	}
	now := p.now()
	ents := make([]core.Entity, 0, len(items))
	for _, f := range items {
		name := first(f["name"])
		if name == "" {
			continue
		}
		e := core.Entity{
			Plugin: p.plugin, Kind: p.Kind(), Name: name, Scope: first(f["scope"]),
			State: first(f["state"]), SeenAt: now, Attrs: map[string]string{},
		}
		for k, v := range f {
			if k != "name" && k != "scope" {
				e.Attrs[k] = strings.Join(v, ",")
			}
		}
		e.Failing = p.failing(f)
		ents = append(ents, e)
		if len(ents) >= MaxEntitiesPerProbe {
			break
		}
	}
	return ents, nil
}

func (p *probe) extract(item any) map[string][]string {
	f := map[string][]string{}
	for k, path := range p.fields {
		if v := path.Strings(item); len(v) > 0 {
			f[k] = v
		}
	}
	return f
}

func (p *probe) failing(f map[string][]string) bool {
	for _, r := range p.rules {
		for _, v := range f[r.field] {
			switch r.op {
			case "equals", "in":
				if r.values[v] {
					return true
				}
			case "matches":
				if r.re.MatchString(v) {
					return true
				}
			}
		}
	}
	return false
}

func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}
