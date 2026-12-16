package cli

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/italo-batista/mcli/internal/plugin"
)

func (a *App) versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version, commit, build date and plugin API version",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			_, _ = fmt.Fprintf(a.Out, "mcli %s (commit %s, built %s, %s/%s, plugin API %d)\n",
				orUnknown(a.Info.Version), orUnknown(a.Info.Commit), orUnknown(a.Info.Date), runtime.GOOS, runtime.GOARCH, plugin.APIVersion)
			return nil
		},
	}
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}
