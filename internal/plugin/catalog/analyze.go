package catalog

import (
	"github.com/italo-batista/mcli/internal/core"
)

// Analysis is the completion position of an input line: which plugin it belongs to,
// what is expected under the cursor and which byte range a completion replaces.
type Analysis struct {
	Request core.CompletionRequest
	Context core.CompletionContext
	Plugin  core.CLIPlugin // nil when completing the tool name itself
}

// Analyze inspects line up to cursor against the active plugins. ok is false when
// nothing should be completed (shell syntax, unknown tool, empty line).
func Analyze(line string, cursor int, plugins []core.CLIPlugin) (a Analysis, ok bool) {
	if cursor < 0 || cursor > len(line) {
		cursor = len(line)
	}
	head := line[:cursor]
	if HasShellOperators(head) {
		return a, false
	}
	toks := Tokenize(head)
	trailing := TrailingSpace(head)
	if len(toks) == 0 {
		return a, false
	}
	req := core.CompletionRequest{Line: line, Cursor: cursor, TokenFrom: cursor}
	if !trailing {
		last := toks[len(toks)-1]
		req.Prefix, req.TokenFrom = last.Text, last.Start
	}
	if len(toks) == 1 && !trailing {
		req.Expect = core.ExpectCommand
		for _, p := range plugins {
			a.Context.Candidates = append(a.Context.Candidates, core.Candidate{Value: p.Binary(), Description: p.Name() + " plugin"})
		}
		a.Context.Expect = core.ExpectCommand
		a.Request = req
		return a, true
	}
	var plug core.CLIPlugin
	for _, p := range plugins {
		if p.Binary() == toks[0].Text {
			plug = p
			break
		}
	}
	if plug == nil {
		return a, false
	}
	words := make([]string, len(toks))
	for i, t := range toks {
		words[i] = t.Text
	}
	cc := plug.Catalog().Complete(words[1:], trailing)
	done := words
	if !trailing {
		done = words[:len(words)-1]
	}
	req.Plugin = plug.Name()
	req.Parsed, _ = plug.Classify(done)
	req.Expect, req.ValueKind, req.Enum = cc.Expect, cc.ValueKind, cc.Enum
	return Analysis{Request: req, Context: cc, Plugin: plug}, true
}
