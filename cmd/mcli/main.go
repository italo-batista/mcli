// Command mcli is an interactive assistant that offers contextual autocomplete and
// next-command suggestions for other CLIs (docker, kubectl, ...) without any LLM.
package main

import (
	"os"

	"github.com/italo-batista/mcli/internal/cli"
)

// Build metadata injected with -ldflags by the Makefile and GoReleaser.
var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	os.Exit(cli.Execute(cli.BuildInfo{Version: version, Commit: commit, Date: date}))
}
