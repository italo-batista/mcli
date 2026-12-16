package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestSignatureParity asserts the Go walker agrees with training/mcli_training/normalize.py
// on the shared fixture, so offline priors use the same keys as the runtime model.
func TestSignatureParity(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	var cases []struct{ Plugin, Line, Signature string }
	b, err := os.ReadFile(filepath.Join(root, "training", "tests", "fixtures", "signatures.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	cats := map[string]*Catalog{}
	for _, c := range cases {
		cat, ok := cats[c.Plugin]
		if !ok {
			var pkg struct {
				Binary  string `json:"binary"`
				Catalog Def    `json:"catalog"`
			}
			pb, err := os.ReadFile(filepath.Join(root, "registry-seed", "plugins", c.Plugin, "plugin.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(pb, &pkg); err != nil {
				t.Fatal(err)
			}
			if cat, err = New(pkg.Binary, pkg.Catalog); err != nil {
				t.Fatal(err)
			}
			cats[c.Plugin] = cat
		}
		if got := cat.Signature(Words(c.Line)); got != c.Signature {
			t.Errorf("%q: go=%q fixture=%q", c.Line, got, c.Signature)
		}
	}
}
