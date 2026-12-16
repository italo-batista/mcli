package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func (a *App) removePluginCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "plugin <name>",
		Short:   "Uninstall a plugin (your local learning data is kept)",
		Example: "  mcli remove plugin kubectl",
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if err := a.store().Remove(args[0]); err != nil {
				return err
			}
			a.Logger.Info("plugin removed", "plugin", args[0])
			_, _ = fmt.Fprintf(a.Out, "✓ removed %s (suggestions for it stop immediately; learned history kept)\n", args[0])
			return nil
		},
	}
}
