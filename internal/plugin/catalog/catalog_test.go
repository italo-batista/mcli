package catalog

import (
	"reflect"
	"testing"

	"github.com/italo-batista/mcli/internal/core"
)

func intp(i int) *int { return &i }

func kubectlDef() Def {
	resources := ArgDef{Name: "resource", Kind: "enum", Enum: []string{"pods", "namespaces", "deployments"},
		Canonical: map[string]string{"po": "pods", "pod": "pods", "ns": "namespaces", "deploy": "deployments", "deployment": "deployments"}}
	nameArg := ArgDef{Name: "name", KindFrom: map[string]string{"pods": "pod", "namespaces": "namespace", "deployments": "deployment"}}
	return Def{
		GlobalFlags: []FlagDef{
			{Name: "--namespace", Short: "-n", TakesValue: true, ValueKind: "namespace", Description: "Namespace scope"},
			{Name: "--context", TakesValue: true, ValueKind: "context"},
		},
		Commands: []CommandDef{
			{Name: "get", Description: "Display resources", Args: []ArgDef{resources, nameArg}, SignatureArg: intp(0),
				Flags: []FlagDef{{Name: "--output", Short: "-o", TakesValue: true, Enum: []string{"json", "yaml", "wide"}}, {Name: "--all-namespaces", Short: "-A"}}},
			{Name: "describe", Description: "Show details", Args: []ArgDef{resources, nameArg}, SignatureArg: intp(0)},
			{Name: "logs", Description: "Print logs", Args: []ArgDef{{Name: "pod", Kind: "pod"}},
				Flags: []FlagDef{{Name: "--follow", Short: "-f", Description: "Stream logs"}, {Name: "--container", Short: "-c", TakesValue: true}}},
			{Name: "exec", Args: []ArgDef{{Name: "pod", Kind: "pod"}},
				Flags: []FlagDef{{Name: "--stdin", Short: "-i"}, {Name: "--tty", Short: "-t"}, {Name: "--container", Short: "-c", TakesValue: true}}},
			{Name: "config", Subcommands: []CommandDef{{Name: "use-context", Args: []ArgDef{{Name: "context", Kind: "context"}}}, {Name: "view"}}},
		},
		Templates: []TemplateDef{
			{Text: "kubectl logs {pod} -n {namespace}", Tags: []string{"diagnostic"}},
			{Text: "kubectl describe pod {pod} -n {namespace}", Tags: []string{"diagnostic"}},
			{Text: "kubectl get pods -n {namespace}"},
		},
	}
}

func mustNew(t *testing.T) *Catalog {
	t.Helper()
	c, err := New("kubectl", kubectlDef())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTokenize(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`kubectl get pods`, []string{"kubectl", "get", "pods"}},
		{`docker run -e "A=b c" img`, []string{"docker", "run", "-e", "A=b c", "img"}},
		{`echo 'it''s' x\ y`, []string{"echo", "its", "x y"}},
		{`  spaced   out  `, []string{"spaced", "out"}},
		{`unterminated "quote here`, []string{"unterminated", "quote here"}},
		{`ünïcödé "ok"`, []string{"ünïcödé", "ok"}},
		{``, []string{}},
	}
	for _, c := range cases {
		got := Words(c.in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Words(%q) = %#v, want %#v", c.in, got, c.want)
		}
	}
	toks := Tokenize(`a "b c"`)
	if toks[1].Start != 2 || toks[1].End != 7 {
		t.Fatalf("spans %+v", toks)
	}
}

func TestShellOperators(t *testing.T) {
	yes := []string{"ls | head", "a && b", "a; b", "a > f", "echo $HOME", "echo `x`", "ls *.go", `echo "$(id)"`, "cd ~"}
	no := []string{"kubectl get pods -o json", "docker run -p 8080:80 nginx", `echo "a|b"`, `echo 'a;b'`, "kubectl logs a-b_c.d"}
	for _, l := range yes {
		if !HasShellOperators(l) {
			t.Errorf("%q should need a shell", l)
		}
	}
	for _, l := range no {
		if HasShellOperators(l) {
			t.Errorf("%q should not need a shell", l)
		}
	}
}

func TestTrailingSpace(t *testing.T) {
	if TrailingSpace("kubectl get") || !TrailingSpace("kubectl get ") || TrailingSpace(`a "b `) || TrailingSpace("") {
		t.Fatal("TrailingSpace wrong")
	}
}

func TestSignature(t *testing.T) {
	c := mustNew(t)
	cases := map[string]string{
		"kubectl get pods":                    "kubectl get pods",
		"kubectl get po":                      "kubectl get pods",
		"kubectl -n shop get pod web-1":       "kubectl get pods",
		"kubectl get pods -o json -n x":       "kubectl get pods",
		"kubectl logs api-1 -f":               "kubectl logs",
		"kubectl config use-context prod":     "kubectl config use-context",
		"kubectl exec -it api -- sh -c 'ls'":  "kubectl exec",
		"kubectl":                             "kubectl",
		"kubectl unknowncmd foo":              "kubectl",
		"kubectl describe deploy web":         "kubectl describe deployments",
	}
	for line, want := range cases {
		if got := c.Signature(Words(line)); got != want {
			t.Errorf("Signature(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestTemplatesCompiled(t *testing.T) {
	c := mustNew(t)
	got := map[string]string{}
	for _, tp := range c.Templates() {
		got[tp.Text] = tp.Signature
	}
	want := map[string]string{
		"kubectl logs {pod} -n {namespace}":         "kubectl logs",
		"kubectl describe pod {pod} -n {namespace}": "kubectl describe pods",
		"kubectl get pods -n {namespace}":           "kubectl get pods",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("templates %v", got)
	}
	if tp := c.Templates()[0]; !tp.HasTag("diagnostic") || !reflect.DeepEqual(tp.Slots, []core.EntityKind{"pod", "namespace"}) || tp.Description != "Print logs" {
		t.Fatalf("template %+v", tp)
	}
}

func TestParseFlagsAndNamespace(t *testing.T) {
	c := mustNew(t)
	p := c.Parse("kubectl", Words("kubectl logs api-1 -n shop --container=app -f"))
	if p.Namespace != "shop" || p.Flags["container"] != "app" || !reflect.DeepEqual(p.Args, []string{"api-1"}) {
		t.Fatalf("parsed %+v", p)
	}
	if _, ok := p.Flags["follow"]; !ok {
		t.Fatal("follow flag not recorded")
	}
	p = c.Parse("kubectl", Words("kubectl exec -it api -c app -- sh"))
	if _, ok := p.Flags["stdin"]; !ok || p.Flags["container"] != "app" || !reflect.DeepEqual(p.Args, []string{"api", "sh"}) {
		t.Fatalf("combined short flags parsed %+v", p)
	}
}

func TestComplete(t *testing.T) {
	c := mustNew(t)
	type exp struct {
		expect core.Expectation
		kind   core.EntityKind
		has    string
		ns     string
	}
	cases := []struct {
		line string
		want exp
	}{
		{"kubectl ge", exp{core.ExpectSubcommand, "", "get", ""}},
		{"kubectl ", exp{core.ExpectSubcommand, "", "logs", ""}},
		{"kubectl logs w", exp{core.ExpectArg, "pod", "", ""}},
		{"kubectl logs ", exp{core.ExpectArg, "pod", "", ""}},
		{"kubectl get ", exp{core.ExpectArg, "", "pods", ""}},
		{"kubectl get pods ", exp{core.ExpectArg, "pod", "", ""}},
		{"kubectl describe po w", exp{core.ExpectArg, "pod", "", ""}},
		{"kubectl get pods -n ", exp{core.ExpectFlagValue, "namespace", "", ""}},
		{"kubectl get pods -o ", exp{core.ExpectFlagValue, "", "json", ""}},
		{"kubectl get pods --", exp{core.ExpectFlag, "", "--output", ""}},
		{"kubectl logs -n shop a", exp{core.ExpectArg, "pod", "", "shop"}},
		{"kubectl config use-context ", exp{core.ExpectArg, "context", "", ""}},
		{"kubectl exec api -- ", exp{core.ExpectArg, "", "", ""}},
		{"kubectl logs api-1 ", exp{core.ExpectArg, "", "", ""}},
	}
	for _, tc := range cases {
		toks := Words(tc.line)[1:]
		cc := c.Complete(toks, TrailingSpace(tc.line))
		if cc.Expect != tc.want.expect || cc.ValueKind != tc.want.kind || cc.Namespace != tc.want.ns {
			t.Errorf("%q: got expect=%s kind=%s ns=%s", tc.line, cc.Expect, cc.ValueKind, cc.Namespace)
		}
		if tc.want.has != "" {
			found := false
			for _, cand := range cc.Candidates {
				if cand.Value == tc.want.has {
					found = true
				}
			}
			if !found {
				t.Errorf("%q: candidate %q missing in %v", tc.line, tc.want.has, cc.Candidates)
			}
		}
	}
}

func TestValidate(t *testing.T) {
	kinds := map[string]bool{"pod": true, "namespace": true, "context": true, "deployment": true}
	if err := kubectlDef().Validate("kubectl", kinds); err != nil {
		t.Fatal(err)
	}
	bad := kubectlDef()
	bad.Templates = append(bad.Templates, TemplateDef{Text: "kubectl logs {container}"})
	if err := bad.Validate("kubectl", kinds); err == nil {
		t.Fatal("undeclared slot accepted")
	}
	bad = kubectlDef()
	bad.Templates = []TemplateDef{{Text: "docker ps"}}
	if err := bad.Validate("kubectl", kinds); err == nil {
		t.Fatal("foreign template accepted")
	}
	bad = kubectlDef()
	bad.Commands[0].SignatureArg = intp(9)
	if err := bad.Validate("kubectl", kinds); err == nil {
		t.Fatal("bad signature_arg accepted")
	}
	bad = kubectlDef()
	bad.Commands[0].Flags = append(bad.Commands[0].Flags, FlagDef{Name: "-x"})
	if err := bad.Validate("kubectl", kinds); err == nil {
		t.Fatal("bad flag accepted")
	}
}
