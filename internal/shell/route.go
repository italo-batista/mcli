// Package shell implements the interactive session: routing of input lines,
// built-ins, session state and the bubbletea model/view.
package shell

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin/catalog"
)

// RouteKind says how an input line is executed.
type RouteKind int

// Route kinds.
const (
	RouteEmpty   RouteKind = iota // nothing to do
	RouteBuiltin                  // handled by the session (exit, quit, cd, clear, help)
	RoutePlugin                   // active plugin binary, executed directly from argv
	RouteShell                    // everything else: passed through to $SHELL -c
)

// Builtins handled by the session itself.
var Builtins = []string{"cd", "clear", "exit", "help", "quit"}

// Route is the routing decision for one input line.
type Route struct {
	Kind    RouteKind
	Line    string
	Builtin string   // RouteBuiltin
	Args    []string // RouteBuiltin arguments
	Argv    []string // RoutePlugin/RouteShell argv
	Plugin  core.CLIPlugin
	Parsed  core.ParsedCommand
}

// RouteLine decides how to run line. Lines that use shell syntax (pipes, redirections,
// globbing, variable expansion, …) or that start with a tool without an active plugin
// are passed through to the user's shell unchanged.
func RouteLine(line string, plugins []core.CLIPlugin) Route {
	line = strings.TrimSpace(line)
	r := Route{Line: line}
	if line == "" {
		return r
	}
	words := catalog.Words(line)
	if len(words) == 0 {
		return r
	}
	if isBuiltin(words[0]) && !hasSequencing(line) {
		r.Kind, r.Builtin, r.Args = RouteBuiltin, words[0], words[1:]
		return r
	}
	if !catalog.HasShellOperators(line) {
		for _, p := range plugins {
			if p.Binary() == words[0] {
				r.Kind, r.Argv, r.Plugin = RoutePlugin, words, p
				r.Parsed, _ = p.Classify(words)
				return r
			}
		}
	}
	r.Kind, r.Argv = RouteShell, []string{UserShell(), "-c", line}
	return r
}

func isBuiltin(w string) bool {
	for _, b := range Builtins {
		if w == b {
			return true
		}
	}
	return false
}

// hasSequencing reports operators that make a line a shell program (cd a && make).
func hasSequencing(line string) bool {
	return strings.ContainsAny(line, "|&;<>`")
}

// UserShell returns $SHELL, falling back to /bin/sh.
func UserShell() string {
	if s := os.Getenv("SHELL"); s != "" && filepath.IsAbs(s) {
		return s
	}
	return "/bin/sh"
}

// ResolveCD computes the target directory of `cd args` from the session directory.
// It supports no argument / "~" (home), "~/x", "-" (previous directory), $VARS and
// relative paths, and verifies the target is an accessible directory.
func ResolveCD(args []string, cwd, prev, home string) (string, error) {
	if len(args) > 1 {
		return "", errors.New("cd: too many arguments")
	}
	target := home
	if len(args) == 1 {
		target = args[0]
	}
	switch {
	case target == "-":
		if prev == "" {
			return "", errors.New("cd: no previous directory")
		}
		target = prev
	case target == "~":
		target = home
	case strings.HasPrefix(target, "~/"):
		target = filepath.Join(home, target[2:])
	}
	target = os.ExpandEnv(target)
	if target == "" {
		return "", errors.New("cd: HOME not set")
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(cwd, target)
	}
	target = filepath.Clean(target)
	st, err := os.Stat(target)
	if err != nil {
		return "", fmt.Errorf("cd: %s: no such file or directory", args0(args, target))
	}
	if !st.IsDir() {
		return "", fmt.Errorf("cd: %s: not a directory", args0(args, target))
	}
	return target, nil
}

func args0(args []string, fallback string) string {
	if len(args) > 0 {
		return args[0]
	}
	return fallback
}

// HelpText is printed by the help built-in.
const HelpText = `mcli interactive session

  Type any command and press Enter to run it. Commands of active plugins get
  contextual suggestions; everything else runs through your shell.

  Tab / →        accept the completion ghost text
  ↑ / ↓          move in the completion list (or browse history when it is closed)
  Alt+1..5       fill the input with a numbered next-command suggestion
  Enter          run the input line (suggestions never run by themselves)
  Ctrl-C         clear the line (or interrupt the running command)
  Ctrl-D         exit on an empty line
  Ctrl-L         clear the screen

  Built-ins: cd, clear, exit, quit, help
`
