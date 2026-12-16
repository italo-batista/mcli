package shell_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/shell"
	"github.com/italo-batista/mcli/internal/testutil"
)

func plugins(t *testing.T, names ...string) []core.CLIPlugin {
	t.Helper()
	var out []core.CLIPlugin
	for _, n := range names {
		p, err := plugin.Load(testutil.ReadFile(t, "internal/plugin/testdata/"+n+".json"), testutil.NewFakeRunner())
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func TestRouteLine(t *testing.T) {
	t.Setenv("SHELL", "/bin/zsh")
	ps := plugins(t, "kubectl")
	cases := []struct {
		line    string
		kind    shell.RouteKind
		builtin string
		argv0   string
	}{
		{"", shell.RouteEmpty, "", ""},
		{"   ", shell.RouteEmpty, "", ""},
		{"kubectl get pods -n shop", shell.RoutePlugin, "", "kubectl"},
		{`kubectl logs "web 2"`, shell.RoutePlugin, "", "kubectl"},
		{"kubectl get pods | grep web", shell.RouteShell, "", "/bin/zsh"},
		{"kubectl get pods > out.txt", shell.RouteShell, "", "/bin/zsh"},
		{"kubectl get pods -n $NS", shell.RouteShell, "", "/bin/zsh"},
		{"docker ps", shell.RouteShell, "", "/bin/zsh"}, // plugin not installed
		{"ls -la", shell.RouteShell, "", "/bin/zsh"},
		{"exit", shell.RouteBuiltin, "exit", ""},
		{"quit", shell.RouteBuiltin, "quit", ""},
		{"cd /tmp", shell.RouteBuiltin, "cd", ""},
		{"cd ~", shell.RouteBuiltin, "cd", ""},
		{"cd /tmp && ls", shell.RouteShell, "", "/bin/zsh"},
		{"clear", shell.RouteBuiltin, "clear", ""},
		{"help", shell.RouteBuiltin, "help", ""},
	}
	for _, c := range cases {
		r := shell.RouteLine(c.line, ps)
		if r.Kind != c.kind || r.Builtin != c.builtin {
			t.Errorf("%q: kind %v builtin %q", c.line, r.Kind, r.Builtin)
			continue
		}
		if c.argv0 != "" && r.Argv[0] != c.argv0 {
			t.Errorf("%q: argv %v", c.line, r.Argv)
		}
		if r.Kind == shell.RouteShell && (r.Argv[1] != "-c" || r.Argv[2] != c.line) {
			t.Errorf("%q: shell argv %v", c.line, r.Argv)
		}
	}
	r := shell.RouteLine("kubectl get pods -n shop", ps)
	if r.Plugin == nil || r.Parsed.Signature != "kubectl get pods" || r.Parsed.Namespace != "shop" {
		t.Fatalf("parsed %+v", r.Parsed)
	}
	if r := shell.RouteLine(`kubectl logs "web 2"`, ps); r.Argv[2] != "web 2" {
		t.Fatalf("quoted argv %v", r.Argv)
	}
}

func TestUserShellFallback(t *testing.T) {
	t.Setenv("SHELL", "")
	if shell.UserShell() != "/bin/sh" {
		t.Fatal(shell.UserShell())
	}
	t.Setenv("SHELL", "relative/sh")
	if shell.UserShell() != "/bin/sh" {
		t.Fatal("relative SHELL accepted")
	}
}

func TestResolveCD(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()
	sub := filepath.Join(cwd, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MCLI_TEST_DIR", sub)
	ok := []struct {
		args []string
		want string
	}{
		{nil, home},
		{[]string{"~"}, home},
		{[]string{"sub"}, sub},
		{[]string{"sub/.."}, cwd},
		{[]string{sub}, sub},
		{[]string{"-"}, "/"},
		{[]string{"$MCLI_TEST_DIR"}, sub},
	}
	for _, c := range ok {
		got, err := shell.ResolveCD(c.args, cwd, "/", home)
		if err != nil || got != c.want {
			t.Errorf("cd %v = %q, %v; want %q", c.args, got, err, c.want)
		}
	}
	for _, bad := range [][]string{{"missing"}, {"file"}, {"a", "b"}} {
		if _, err := shell.ResolveCD(bad, cwd, "", home); err == nil {
			t.Errorf("cd %v: expected error", bad)
		}
	}
	if _, err := shell.ResolveCD([]string{"-"}, cwd, "", home); err == nil {
		t.Error("cd - without previous dir accepted")
	}
}
