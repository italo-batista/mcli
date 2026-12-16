// Package catalog implements the command catalog of a declarative plugin: the
// line tokenizer, the catalog walker that computes signatures and completion
// contexts, and the template model.
package catalog

import "strings"

// Token is a shell-like word with its byte span in the original line.
type Token struct {
	Text  string // unquoted text
	Start int    // byte offset of the first character (including opening quote)
	End   int    // byte offset after the last character
}

// Tokenize splits a line into words honouring single quotes, double quotes and
// backslash escapes (no expansion). Unterminated quotes extend to end of line.
func Tokenize(line string) []Token {
	var out []Token
	var b strings.Builder
	in := false
	start := 0
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else if c == '\\' && quote == '"' && i+1 < len(line) {
				i++
				b.WriteByte(line[i])
			} else {
				b.WriteByte(c)
			}
		case c == ' ' || c == '\t' || c == '\n':
			if in {
				out = append(out, Token{Text: b.String(), Start: start, End: i})
				b.Reset()
				in = false
			}
		default:
			if !in {
				in, start = true, i
			}
			switch c {
			case '\'', '"':
				quote = c
			case '\\':
				if i+1 < len(line) {
					i++
					b.WriteByte(line[i])
				}
			default:
				b.WriteByte(c)
			}
		}
	}
	if in {
		out = append(out, Token{Text: b.String(), Start: start, End: len(line)})
	}
	return out
}

// Words returns only the texts of Tokenize(line).
func Words(line string) []string {
	toks := Tokenize(line)
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = t.Text
	}
	return out
}

// HasShellOperators reports whether the line uses shell syntax outside quotes
// (pipes, redirections, sequencing, background, substitutions, globbing, env
// expansion). Such lines are executed through the user's shell.
func HasShellOperators(line string) bool {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			} else if c == '\\' && quote == '"' {
				i++
			} else if quote == '"' && (c == '$' || c == '`') {
				return true
			}
			continue
		}
		switch c {
		case '\\':
			i++
		case '\'', '"':
			quote = c
		case '|', '&', ';', '<', '>', '`', '$', '*', '?', '(', ')', '~':
			return true
		}
	}
	return false
}

// TrailingSpace reports whether the line ends with unquoted whitespace, i.e. the
// last word is complete.
func TrailingSpace(line string) bool {
	if line == "" {
		return false
	}
	toks := Tokenize(line)
	if len(toks) == 0 {
		return true
	}
	return toks[len(toks)-1].End < len(line)
}
