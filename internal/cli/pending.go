package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"
)

// Commands implemented in later phases of tasks.md.
var errPending = errors.New("not implemented yet")

func (a *App) shellCmd() *cobra.Command         { return &cobra.Command{Use: "shell", Hidden: true} }
func (a *App) runShell(context.Context) error   { return errPending }
func (a *App) updatePluginsCmd() *cobra.Command { return &cobra.Command{Use: "plugins", Hidden: true} }
func (a *App) removePluginCmd() *cobra.Command  { return &cobra.Command{Use: "plugin", Hidden: true} }
func (a *App) configCmd() *cobra.Command        { return &cobra.Command{Use: "config", Hidden: true} }
func (a *App) historyCmd() *cobra.Command       { return &cobra.Command{Use: "history", Hidden: true} }
func (a *App) doctorCmd() *cobra.Command        { return &cobra.Command{Use: "doctor", Hidden: true} }
func (a *App) versionCmd() *cobra.Command       { return &cobra.Command{Use: "version", Hidden: true} }
