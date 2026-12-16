// Package jsonpath implements the minimal, non-executable path language used by
// declarative plugin probes: dot-separated segments with optional "[]" (iterate)
// or "[N]" (index) suffixes, e.g. "items[].metadata.name" or "spec.containers[0].image".
package jsonpath

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// MaxDepth is the maximum number of segments in a path.
const MaxDepth = 12

var segRe = regexp.MustCompile(`^([A-Za-z0-9_-]+)(\[\]|\[[0-9]{1,4}\])?$`)

type segment struct {
	key   string
	iter  bool
	index int // -1 when unused
}

// Path is a compiled path.
type Path struct {
	src  string
	segs []segment
}

// String returns the source of the path.
func (p Path) String() string { return p.src }

// Compile parses a path. An empty string yields the identity path.
func Compile(src string) (Path, error) {
	p := Path{src: src}
	if src == "" {
		return p, nil
	}
	parts := strings.Split(src, ".")
	if len(parts) > MaxDepth {
		return p, fmt.Errorf("path %q deeper than %d segments", src, MaxDepth)
	}
	for _, part := range parts {
		m := segRe.FindStringSubmatch(part)
		if m == nil {
			return p, fmt.Errorf("invalid path segment %q in %q", part, src)
		}
		s := segment{key: m[1], index: -1}
		switch {
		case m[2] == "[]":
			s.iter = true
		case m[2] != "":
			n, _ := strconv.Atoi(m[2][1 : len(m[2])-1])
			s.index = n
		}
		p.segs = append(p.segs, s)
	}
	return p, nil
}

// MustCompile is Compile that panics; for tests and constants.
func MustCompile(src string) Path {
	p, err := Compile(src)
	if err != nil {
		panic(err)
	}
	return p
}

// Eval returns every value reached by the path in v (decoded JSON). Missing keys
// yield no values; iteration flattens arrays.
func (p Path) Eval(v any) []any {
	cur := []any{v}
	for _, s := range p.segs {
		var next []any
		for _, c := range cur {
			m, ok := c.(map[string]any)
			if !ok {
				continue
			}
			child, ok := m[s.key]
			if !ok || child == nil {
				continue
			}
			switch {
			case s.iter:
				if arr, ok := child.([]any); ok {
					next = append(next, arr...)
				}
			case s.index >= 0:
				if arr, ok := child.([]any); ok && s.index < len(arr) {
					next = append(next, arr[s.index])
				}
			default:
				next = append(next, child)
			}
		}
		cur = next
	}
	return cur
}

// Strings evaluates the path and returns scalar values formatted as strings,
// skipping objects, arrays and empty strings.
func (p Path) Strings(v any) []string {
	var out []string
	for _, x := range p.Eval(v) {
		switch t := x.(type) {
		case string:
			if t != "" {
				out = append(out, t)
			}
		case float64:
			out = append(out, strconv.FormatFloat(t, 'f', -1, 64))
		case bool:
			out = append(out, strconv.FormatBool(t))
		}
	}
	return out
}
