package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/history"
	"github.com/italo-batista/mcli/internal/recommender/defaultmodel"
)

func (a *App) historyCmd() *cobra.Command {
	h := &cobra.Command{Use: "history", Short: "Manage the local command history used for personalization"}
	var yes bool
	clear := &cobra.Command{
		Use:   "clear",
		Short: "Delete the local history and learned personalization (plugin priors are kept)",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if err := a.confirm("Delete your local command history and learned suggestions?", yes); err != nil {
				return err
			}
			if err := history.NewStore(a.Dirs.HistoryFile(), 0).Clear(); err != nil {
				return core.NewUserError(core.ExitCodeGeneric, "cannot clear history", err.Error(), "check permissions of "+a.Dirs.Data, err)
			}
			if err := defaultmodel.ClearProfile(a.Dirs.ProfileFile()); err != nil {
				return core.NewUserError(core.ExitCodeGeneric, "cannot clear personalization", err.Error(), "check permissions of "+a.Dirs.Data, err)
			}
			a.Logger.Info("history cleared")
			_, _ = fmt.Fprintln(a.Out, "✓ History and personalization cleared. Suggestions now use plugin priors only.")
			return nil
		},
	}
	clear.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	h.AddCommand(clear)
	return h
}
