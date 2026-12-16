package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/registry"
)

func TestBuildSeed(t *testing.T) {
	out := t.TempDir()
	ix, err := registry.BuildDist("../../registry-seed/plugins", out, "", time.Unix(0, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(ix.Plugins) != 2 || ix.Plugins[0].Name != "docker" || ix.Plugins[1].Name != "kubectl" {
		t.Fatalf("index %+v", ix)
	}
	for _, p := range ix.Plugins {
		v := p.Versions[0]
		b, err := os.ReadFile(filepath.Join(out, v.URL))
		if err != nil {
			t.Fatal(err)
		}
		if registry.SHA256Hex(b) != v.SHA256 || int64(len(b)) != v.Size {
			t.Fatalf("%s checksum/size mismatch", p.Name)
		}
		pkg, err := plugin.Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if pkg.Priors == nil || len(pkg.Priors.Transitions) == 0 {
			t.Fatalf("%s: priors not merged", p.Name)
		}
	}
	ib, _ := os.ReadFile(filepath.Join(out, "index.json"))
	if _, err := registry.DecodeIndex(ib); err != nil {
		t.Fatal(err)
	}
	// Deterministic output.
	out2 := t.TempDir()
	_, _ = registry.BuildDist("../../registry-seed/plugins", out2, "", time.Unix(0, 0).UTC())
	a, _ := os.ReadFile(filepath.Join(out, "index.json"))
	b, _ := os.ReadFile(filepath.Join(out2, "index.json"))
	if string(a) != string(b) {
		t.Fatal("build not deterministic")
	}
}

func TestBuildBaseURLAndInvalid(t *testing.T) {
	ix, err := registry.BuildDist("../../registry-seed/plugins", t.TempDir(), "https://example.com/r/", time.Now())
	if err != nil || ix.Plugins[0].Versions[0].URL != "https://example.com/r/docker-1.0.0.json" {
		t.Fatalf("%v %v", ix, err)
	}
	in := t.TempDir()
	_ = os.MkdirAll(filepath.Join(in, "bad"), 0o755)
	_ = os.WriteFile(filepath.Join(in, "bad", "plugin.json"), []byte(`{"plugin_api_version":1,"name":"bad"}`), 0o644)
	if _, err := registry.BuildDist(in, t.TempDir(), "", time.Now()); err == nil {
		t.Fatal("invalid plugin accepted")
	}
}
