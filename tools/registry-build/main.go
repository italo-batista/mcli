// Command registry-build assembles publishable plugin packages and the registry
// index from registry-seed sources:
//
//	go run ./tools/registry-build -in registry-seed/plugins -out registry-seed/dist [-base-url URL]
//
// For each <in>/<name>/plugin.json it merges <name>/priors.json (if present),
// validates the result with the same code the CLI uses, writes
// <out>/<name>-<version>.json and finally <out>/index.json with SHA-256 and sizes.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/italo-batista/mcli/internal/registry"
)

func main() {
	in := flag.String("in", "registry-seed/plugins", "directory with <name>/plugin.json sources")
	out := flag.String("out", "registry-seed/dist", "output directory")
	base := flag.String("base-url", "", "absolute base URL for package URLs (default: relative URLs)")
	flag.Parse()
	ix, err := registry.BuildDist(*in, *out, *base, time.Now().UTC())
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "registry-build:", err)
		os.Exit(1)
	}
	for _, p := range ix.Plugins {
		for _, v := range p.Versions {
			fmt.Printf("%s %s sha256=%s size=%d\n", p.Name, v.Version, v.SHA256, v.Size)
		}
	}
}
