package plugin_test

import (
	"testing"

	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/testutil"
)

// TestSeedPluginsValid ensures registry-seed sources decode and validate.
func TestSeedPluginsValid(t *testing.T) {
	for _, n := range []string{"docker", "kubectl"} {
		p, err := plugin.Load(testutil.ReadFile(t, "registry-seed/plugins/"+n+"/plugin.json"), testutil.NewFakeRunner())
		if err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		for _, tp := range p.Catalog().Templates() {
			if tp.Signature == n {
				t.Errorf("%s template %q has no command signature", n, tp.Text)
			}
		}
	}
}
