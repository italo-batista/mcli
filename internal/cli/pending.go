package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

// Commands implemented in later phases of tasks.md.
var errPending = errors.New("not implemented yet")

func (a *App) configCmd() *cobra.Command  { return &cobra.Command{Use: "config", Hidden: true} }
func (a *App) doctorCmd() *cobra.Command  { return &cobra.Command{Use: "doctor", Hidden: true} }
func (a *App) versionCmd() *cobra.Command { return &cobra.Command{Use: "version", Hidden: true} }
