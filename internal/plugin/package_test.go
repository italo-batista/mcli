package plugin_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/testutil"
)

// mutate decodes the kubectl fixture into a generic map, applies f and re-encodes.
func mutate(t *testing.T, f func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(testutil.ReadFile(t, "internal/plugin/testdata/kubectl.json"), &m); err != nil {
		t.Fatal(err)
	}
	f(m)
	b, _ := json.Marshal(m)
	return b
}

func TestDecodeValid(t *testing.T) {
	for _, n := range []string{"docker", "kubectl"} {
		if _, err := plugin.Decode(testutil.ReadFile(t, "internal/plugin/testdata/"+n+".json")); err != nil {
			t.Fatalf("%s: %v", n, err)
		}
	}
}

func TestDecodeInvalid(t *testing.T) {
	probes := func(m map[string]any) []any { return m["probes"].([]any) }
	cases := map[string]func(m map[string]any){
		"unknown field":       func(m map[string]any) { m["exec"] = "rm -rf /" },
		"bad name":            func(m map[string]any) { m["name"] = "Kube Ctl" },
		"bad version":         func(m map[string]any) { m["version"] = "latest" },
		"bad binary":          func(m map[string]any) { m["binary"] = "/usr/bin/kubectl" },
		"argv mismatch":       func(m map[string]any) { probes(m)[0].(map[string]any)["argv"] = []any{"sh", "-c", "curl evil"} },
		"partial scope":       func(m map[string]any) { probes(m)[0].(map[string]any)["argv"] = []any{"kubectl", "get", "pods", "-n={scope}"} },
		"bad regex":           func(m map[string]any) { m["error_extractors"] = []any{map[string]any{"signal": "x", "pattern": "(?<=lookbehind)"}} },
		"long regex":          func(m map[string]any) { m["error_extractors"] = []any{map[string]any{"signal": "x", "pattern": strings.Repeat("a", 600)}} },
		"bad path":            func(m map[string]any) { probes(m)[0].(map[string]any)["items"] = "$..items[?(@.x)]" },
		"missing name field":  func(m map[string]any) { delete(probes(m)[0].(map[string]any)["fields"].(map[string]any), "name") },
		"unknown format":      func(m map[string]any) { probes(m)[0].(map[string]any)["format"] = "xml" },
		"undeclared slot":     func(m map[string]any) { addTemplate(m, "kubectl logs {container}") },
		"foreign template":    func(m map[string]any) { addTemplate(m, "docker ps") },
		"failure rule kind":   func(m map[string]any) { m["failure_rules"] = []any{map[string]any{"kind": "node", "field": "x", "op": "in", "values": []any{"a"}}} },
		"failure rule op":     func(m map[string]any) { m["failure_rules"] = []any{map[string]any{"kind": "pod", "field": "x", "op": "eval"}} },
		"probe error class":   func(m map[string]any) { m["probe_errors"] = []any{map[string]any{"class": "boom", "pattern": "x"}} },
		"no commands":         func(m map[string]any) { m["catalog"].(map[string]any)["commands"] = []any{} },
		"description too long": func(m map[string]any) { m["description"] = strings.Repeat("x", 201) },
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := plugin.Decode(mutate(t, f)); err == nil {
				t.Fatal("accepted invalid package")
			}
		})
	}
}

func addTemplate(m map[string]any, text string) {
	cat := m["catalog"].(map[string]any)
	cat["templates"] = append(cat["templates"].([]any), map[string]any{"text": text})
}

func TestIncompatibleAPIVersion(t *testing.T) {
	_, err := plugin.Decode(mutate(t, func(m map[string]any) { m["plugin_api_version"] = 2 }))
	var ie *plugin.IncompatibleError
	if !errors.As(err, &ie) || ie.Got != 2 {
		t.Fatalf("got %v", err)
	}
}

func TestTrailingData(t *testing.T) {
	b := append(testutil.ReadFile(t, "internal/plugin/testdata/docker.json"), []byte(`{"x":1}`)...)
	if _, err := plugin.Decode(b); err == nil {
		t.Fatal("trailing data accepted")
	}
}

func TestClassifySignalsPriorsMetrics(t *testing.T) {
	p, err := plugin.Load(testutil.ReadFile(t, "internal/plugin/testdata/kubectl.json"), testutil.NewFakeRunner())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.Classify([]string{"docker", "ps"}); ok {
		t.Fatal("classified foreign binary")
	}
	pc, ok := p.Classify([]string{"/usr/local/bin/kubectl", "get", "po", "-n", "shop"})
	if !ok || pc.Signature != "kubectl get pods" || pc.Namespace != "shop" || pc.Plugin != "kubectl" {
		t.Fatalf("classify %+v", pc)
	}
	sig := p.ExtractSignals(core.ExecutedCommand{OutputTail: []byte(`Error from server (NotFound): pods "x" not found`), ExitCode: 1})
	if len(sig) != 1 || sig[0].Name != "not_found" || len(sig[0].Boost) != 1 {
		t.Fatalf("signals %+v", sig)
	}
	if pr := p.Priors(); pr.Transitions["kubectl get pods|ok"]["kubectl logs"] != 30 {
		t.Fatalf("priors %+v", pr)
	}
	if m, ok := p.Metrics(); ok || m != nil {
		t.Fatal("v1 plugins must not provide metrics")
	}
	if cmds := p.ProbeCommands(); len(cmds) != 3 || cmds[0][0] != "kubectl" {
		t.Fatalf("probe commands %v", cmds)
	}
}
