// Package cli wires the mcli command tree (cobra) to the internal packages.
package cli

import (
	"os"

	"github.com/spf13/cobra"
)

// BuildInfo carries version metadata injected at build time.
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

// Execute runs the root command and returns the process exit code.
func Execute(info BuildInfo) int {
	root := &cobra.Command{Use: "mcli", SilenceUsage: true, SilenceErrors: true}
	if err := root.Execute(); err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		return 1
	}
	return 0
}
