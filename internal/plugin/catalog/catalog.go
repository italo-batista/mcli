package catalog

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/italo-batista/mcli/internal/core"
)

// CommandDef is a (sub)command in a plugin catalog (data-model.md Catalog.Command).
type CommandDef struct {
	Name        string       `json:"name"`
	Aliases     []string     `json:"aliases,omitempty"`
	Description string       `json:"description,omitempty"`
	Subcommands []CommandDef `json:"subcommands,omitempty"`
	Flags       []FlagDef    `json:"flags,omitempty"`
	Args        []ArgDef     `json:"args,omitempty"`
	// SignatureArg is the index of the positional argument that joins the
	// signature (e.g. 0 for the resource type of "kubectl get pods").
	SignatureArg *int `json:"signature_arg,omitempty"`
}

// FlagDef describes a flag (data-model.md Catalog.Flag).
type FlagDef struct {
	Name        string   `json:"name"`            // long form, e.g. "--namespace"
	Short       string   `json:"short,omitempty"` // e.g. "-n"
	Description string   `json:"description,omitempty"`
	TakesValue  bool     `json:"takes_value,omitempty"`
	ValueKind   string   `json:"value_kind,omitempty"` // entity kind of the value
	Enum        []string `json:"enum,omitempty"`
}

// ArgDef describes a positional argument (data-model.md Catalog.Arg).
type ArgDef struct {
	Name string `json:"name"`
	// Kind is an entity kind ("pod", "container", ...) or "enum" or "any".
	Kind string   `json:"kind,omitempty"`
	Enum []string `json:"enum,omitempty"`
	// Canonical maps enum aliases to canonical values used in signatures ("po" -> "pods").
	Canonical map[string]string `json:"canonical,omitempty"`
	// KindFrom resolves the entity kind from the previous positional value
	// ("pod" -> "pod", "deployment" -> "deployment").
	KindFrom   map[string]string `json:"kind_from,omitempty"`
	Repeatable bool              `json:"repeatable,omitempty"`
}

// TemplateDef is a suggestion template (data-model.md Catalog.Template).
type TemplateDef struct {
	Text        string   `json:"text"`
	Tags        []string `json:"tags,omitempty"`
	Description string   `json:"description,omitempty"`
}

// Def is the catalog section of a plugin package.
type Def struct {
	GlobalFlags []FlagDef     `json:"global_flags,omitempty"`
	Commands    []CommandDef  `json:"commands"`
	Templates   []TemplateDef `json:"templates,omitempty"`
}

// SlotRe matches template slots such as {pod}.
var SlotRe = regexp.MustCompile(`\{([a-z][a-z0-9_-]*)\}`)

// Catalog is the compiled catalog of one tool. It implements core.Catalog.
type Catalog struct {
	binary    string
	root      *CommandDef
	global    []FlagDef
	templates []core.Template
}

// New compiles a catalog definition for binary.
func New(binary string, d Def) (*Catalog, error) {
	c := &Catalog{binary: binary, global: d.GlobalFlags}
	c.root = &CommandDef{Name: binary, Subcommands: d.Commands}
	for _, t := range d.Templates {
		words := Words(t.Text)
		if len(words) == 0 || words[0] != binary {
			return nil, fmt.Errorf("template %q must start with %q", t.Text, binary)
		}
		var slots []core.EntityKind
		for _, m := range SlotRe.FindAllStringSubmatch(t.Text, -1) {
			slots = append(slots, core.EntityKind(m[1]))
		}
		w := c.walk(words[1:])
		desc := t.Description
		if desc == "" && w.node != nil {
			desc = w.node.Description
		}
		c.templates = append(c.templates, core.Template{
			Text: t.Text, Signature: c.signatureOf(w), Tags: t.Tags, Description: desc, Slots: slots,
		})
	}
	return c, nil
}

// Templates implements core.Catalog.
func (c *Catalog) Templates() []core.Template { return c.templates }

// Binary returns the tool binary name.
func (c *Catalog) Binary() string { return c.binary }

// Commands returns the top-level commands.
func (c *Catalog) Commands() []CommandDef { return c.root.Subcommands }

// walkState is the result of walking complete tokens.
type walkState struct {
	node        *CommandDef
	chain       []*CommandDef // root..node
	path        []string
	positionals []string
	flags       map[string]string
	pending     *FlagDef // flag waiting for its value
	afterDashes bool
}

func findSub(n *CommandDef, word string) *CommandDef {
	for i := range n.Subcommands {
		s := &n.Subcommands[i]
		if s.Name == word {
			return s
		}
		for _, a := range s.Aliases {
			if a == word {
				return s
			}
		}
	}
	return nil
}

func (c *Catalog) findFlag(chain []*CommandDef, name string) *FlagDef {
	for i := len(chain) - 1; i >= 0; i-- {
		for j := range chain[i].Flags {
			f := &chain[i].Flags[j]
			if f.Name == name || (f.Short != "" && f.Short == name) {
				return f
			}
		}
	}
	for j := range c.global {
		f := &c.global[j]
		if f.Name == name || (f.Short != "" && f.Short == name) {
			return f
		}
	}
	return nil
}

func flagKey(f *FlagDef, raw string) string {
	if f != nil {
		return strings.TrimLeft(f.Name, "-")
	}
	return strings.TrimLeft(raw, "-")
}

func (c *Catalog) walk(words []string) walkState {
	w := walkState{node: c.root, chain: []*CommandDef{c.root}, flags: map[string]string{}}
	for _, tok := range words {
		if w.pending != nil {
			w.flags[flagKey(w.pending, "")] = tok
			w.pending = nil
			continue
		}
		if w.afterDashes {
			w.positionals = append(w.positionals, tok)
			continue
		}
		if tok == "--" {
			w.afterDashes = true
			continue
		}
		if strings.HasPrefix(tok, "-") && len(tok) > 1 {
			name, val, hasVal := strings.Cut(tok, "=")
			f := c.findFlag(w.chain, name)
			if f == nil && !strings.HasPrefix(name, "--") && len(name) > 2 {
				// Combined short flags such as -it: the last one may take a value.
				last := c.findFlag(w.chain, "-"+name[len(name)-1:])
				for _, ch := range name[1 : len(name)-1] {
					sf := c.findFlag(w.chain, "-"+string(ch))
					w.flags[flagKey(sf, "-"+string(ch))] = ""
				}
				if last != nil && last.TakesValue && !hasVal {
					w.pending = last
					continue
				}
				w.flags[flagKey(last, "-"+name[len(name)-1:])] = val
				continue
			}
			switch {
			case hasVal:
				w.flags[flagKey(f, name)] = val
			case f != nil && f.TakesValue:
				w.pending = f
			default:
				w.flags[flagKey(f, name)] = ""
			}
			continue
		}
		if len(w.positionals) == 0 {
			if sub := findSub(w.node, tok); sub != nil {
				w.node = sub
				w.chain = append(w.chain, sub)
				w.path = append(w.path, sub.Name)
				continue
			}
		}
		w.positionals = append(w.positionals, tok)
	}
	return w
}

func canonical(a *ArgDef, v string) string {
	if a != nil && a.Canonical != nil {
		if cv, ok := a.Canonical[v]; ok {
			return cv
		}
	}
	return v
}

func argAt(n *CommandDef, i int) *ArgDef {
	if n == nil || len(n.Args) == 0 {
		return nil
	}
	if i < len(n.Args) {
		return &n.Args[i]
	}
	if last := &n.Args[len(n.Args)-1]; last.Repeatable {
		return last
	}
	return nil
}

func (c *Catalog) signatureOf(w walkState) string {
	parts := append([]string{c.binary}, w.path...)
	if w.node != nil && w.node.SignatureArg != nil {
		i := *w.node.SignatureArg
		if i < len(w.positionals) && !SlotRe.MatchString(w.positionals[i]) {
			parts = append(parts, canonical(argAt(w.node, i), w.positionals[i]))
		}
	}
	return strings.Join(parts, " ")
}

// Signature implements core.Catalog. argv[0] is the binary.
func (c *Catalog) Signature(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	return c.signatureOf(c.walk(argv[1:]))
}

// Parse interprets argv (argv[0] is the binary) into a ParsedCommand.
func (c *Catalog) Parse(plugin string, argv []string) core.ParsedCommand {
	w := c.walk(argv[1:])
	ns := w.flags["namespace"]
	return core.ParsedCommand{
		Plugin: plugin, Argv: argv, Path: w.path, Signature: c.signatureOf(w),
		Flags: w.flags, Args: w.positionals, Namespace: ns,
	}
}

// Complete implements core.Catalog: tokens exclude the binary.
func (c *Catalog) Complete(tokens []string, trailingSpace bool) core.CompletionContext {
	done := tokens
	partial := ""
	if !trailingSpace && len(tokens) > 0 {
		done, partial = tokens[:len(tokens)-1], tokens[len(tokens)-1]
	}
	w := c.walk(done)
	cc := core.CompletionContext{Path: w.path, Namespace: w.flags["namespace"]}
	if w.pending != nil {
		cc.Expect = core.ExpectFlagValue
		cc.ValueKind = core.EntityKind(w.pending.ValueKind)
		cc.Enum = w.pending.Enum
		for _, e := range w.pending.Enum {
			cc.Candidates = append(cc.Candidates, core.Candidate{Value: e})
		}
		return cc
	}
	if w.afterDashes {
		cc.Expect = core.ExpectArg
		return cc
	}
	if strings.HasPrefix(partial, "-") {
		cc.Expect = core.ExpectFlag
		cc.Candidates = c.flagCandidates(w.chain)
		return cc
	}
	cc.Expect = core.ExpectArg
	if len(w.positionals) == 0 && len(w.node.Subcommands) > 0 {
		cc.Expect = core.ExpectSubcommand
		for _, s := range w.node.Subcommands {
			cc.Candidates = append(cc.Candidates, core.Candidate{Value: s.Name, Description: s.Description})
		}
	}
	if a := argAt(w.node, len(w.positionals)); a != nil {
		kind := a.Kind
		if a.KindFrom != nil && len(w.positionals) > 0 {
			prev := w.positionals[len(w.positionals)-1]
			prevArg := argAt(w.node, len(w.positionals)-1)
			kind = a.KindFrom[canonical(prevArg, prev)]
			if kind == "" {
				kind = a.KindFrom[prev]
			}
		}
		if kind != "" && kind != "enum" && kind != "any" {
			cc.ValueKind = core.EntityKind(kind)
		}
		cc.Enum = a.Enum
		for _, e := range a.Enum {
			cc.Candidates = append(cc.Candidates, core.Candidate{Value: e})
		}
	}
	return cc
}

func (c *Catalog) flagCandidates(chain []*CommandDef) []core.Candidate {
	seen := map[string]bool{}
	var out []core.Candidate
	add := func(fs []FlagDef) {
		for _, f := range fs {
			if seen[f.Name] {
				continue
			}
			seen[f.Name] = true
			out = append(out, core.Candidate{Value: f.Name, Description: f.Description})
		}
	}
	for i := len(chain) - 1; i >= 0; i-- {
		add(chain[i].Flags)
	}
	add(c.global)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	return out
}

// Validate checks catalog invariants given the set of declared entity kinds.
func (d Def) Validate(binary string, kinds map[string]bool) error {
	var walk func(prefix string, cmds []CommandDef) error
	walk = func(prefix string, cmds []CommandDef) error {
		seen := map[string]bool{}
		for _, c := range cmds {
			if c.Name == "" || strings.ContainsAny(c.Name, " \t") {
				return fmt.Errorf("invalid command name %q under %q", c.Name, prefix)
			}
			if seen[c.Name] {
				return fmt.Errorf("duplicate command %q under %q", c.Name, prefix)
			}
			seen[c.Name] = true
			for _, f := range c.Flags {
				if err := f.validate(); err != nil {
					return fmt.Errorf("%s %s: %w", prefix, c.Name, err)
				}
			}
			if c.SignatureArg != nil && (*c.SignatureArg < 0 || *c.SignatureArg >= len(c.Args)) {
				return fmt.Errorf("%s %s: signature_arg out of range", prefix, c.Name)
			}
			if err := walk(prefix+" "+c.Name, c.Subcommands); err != nil {
				return err
			}
		}
		return nil
	}
	for _, f := range d.GlobalFlags {
		if err := f.validate(); err != nil {
			return fmt.Errorf("global flag: %w", err)
		}
	}
	if len(d.Commands) == 0 {
		return fmt.Errorf("catalog has no commands")
	}
	if err := walk(binary, d.Commands); err != nil {
		return err
	}
	for _, t := range d.Templates {
		w := Words(t.Text)
		if len(w) < 2 || w[0] != binary {
			return fmt.Errorf("template %q must start with %q and a command", t.Text, binary)
		}
		for _, m := range SlotRe.FindAllStringSubmatch(t.Text, -1) {
			if !kinds[m[1]] {
				return fmt.Errorf("template %q uses undeclared entity kind %q", t.Text, m[1])
			}
		}
	}
	return nil
}

func (f FlagDef) validate() error {
	if !strings.HasPrefix(f.Name, "--") || len(f.Name) < 3 {
		return fmt.Errorf("flag %q must start with --", f.Name)
	}
	if f.Short != "" && (len(f.Short) != 2 || f.Short[0] != '-') {
		return fmt.Errorf("short flag %q must look like -x", f.Short)
	}
	return nil
}
