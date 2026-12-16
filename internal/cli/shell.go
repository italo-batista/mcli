package cli

import (
	"context"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/entities"
	"github.com/italo-batista/mcli/internal/history"
	"github.com/italo-batista/mcli/internal/recommender"
	"github.com/italo-batista/mcli/internal/shell"
	"github.com/italo-batista/mcli/internal/telemetry"
)

func (a *App) shellCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "shell",
		Short: "Start the interactive session (same as running mcli without arguments)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runShell(cmd.Context())
		},
	}
}

// loadPlugins returns the verified active plugins, reporting broken ones on stderr.
func (a *App) loadPlugins() []core.CLIPlugin { return a.loadPluginsTo(true) }

// loadPluginsTo loads plugins; with report=false problems are only logged (used while
// the TUI owns the terminal).
func (a *App) loadPluginsTo(report bool) []core.CLIPlugin {
	loaded, errs := a.store().LoadActive(a.Runner)
	for _, err := range errs {
		if report {
			_, _ = fmt.Fprintf(a.Err, "⚠ %s\n", err)
		}
		a.Logger.Warn("plugin not loaded", "err", err.Error())
	}
	out := make([]core.CLIPlugin, 0, len(loaded))
	for _, p := range loaded {
		out = append(out, p)
	}
	return out
}

// buildSession assembles the session from configuration, plugins and the strategy.
func (a *App) buildSession(plugins []core.CLIPlugin) (*shell.Session, error) {
	strategy, err := recommender.New(a.Cfg.Model(), recommender.Deps{
		Plugins: plugins, ProfilePath: a.Dirs.ProfileFile(), Metrics: telemetry.Default,
	})
	if err != nil {
		return nil, err
	}
	if w, ok := strategy.(interface{ Warning() error }); ok && w.Warning() != nil {
		_, _ = fmt.Fprintf(a.Err, "⚠ %s\n", w.Warning())
	}
	var hist *history.Store
	if a.Cfg.HistoryEnabled() {
		hist = history.NewStore(a.Dirs.HistoryFile(), 0)
	}
	dir, err := os.Getwd()
	if err != nil {
		dir = "/"
	}
	home, _ := os.UserHomeDir()
	ents := entities.NewManager(plugins, entities.Options{
		TTL: a.Cfg.CacheTTL(), Timeout: a.Cfg.ProbeTimeout(), Metrics: telemetry.Default,
	})
	return shell.NewSession(shell.Options{
		Dir: dir, Home: home, Plugins: plugins, Entities: ents, Strategy: strategy,
		History: hist, Limit: a.Cfg.SuggestionsMax(), Logger: a.Logger,
	}), nil
}

func (a *App) runShell(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if a.IsTTY == nil || !a.IsTTY() {
		return core.NewUserError(core.ExitCodeUsage, "the interactive session needs a terminal",
			"stdin/stdout is not a TTY",
			"run `mcli` from an interactive terminal; non-interactive commands such as `mcli list plugins` work anywhere", nil)
	}
	plugins := a.loadPlugins()
	if len(plugins) == 0 {
		_, _ = fmt.Fprintln(a.Out, "No plugins installed — run `mcli init` or `mcli add plugin docker` to get suggestions.")
		_, _ = fmt.Fprintln(a.Out, "Commands still run through your shell.")
	} else {
		names := make([]string, len(plugins))
		for i, p := range plugins {
			names[i] = p.Name() + " " + p.Version()
		}
		_, _ = fmt.Fprintf(a.Out, "mcli %s · plugins: %v · type `help` for keys, `exit` to leave\n", a.Info.Version, names)
	}
	s, err := a.buildSession(plugins)
	if err != nil {
		return err
	}
	defer s.Close()

	start := time.Now()
	a.Logger.Info("session start", "session", s.ID(), "plugins", len(plugins))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go s.AutoFlush(ctx, shell.FlushInterval)
	m := shell.NewModel(ctx, s, nil).WithReloader(&shell.Reloader{Path: a.Dirs.InstalledFile(), Load: func() []core.CLIPlugin { return a.loadPluginsTo(false) }})
	input := tea.WithInput(a.In)
	if a.In == os.Stdin {
		// Read keys from /dev/tty: on macOS only that path gives bubbletea (and the PTY
		// passthrough) an input reader that can really be cancelled while a command runs.
		input = tea.WithInputTTY()
	}
	p := tea.NewProgram(m, input, tea.WithOutput(a.Out), tea.WithContext(ctx))
	_, err = p.Run()
	a.Logger.Info("session end", "session", s.ID(), "duration_ms", time.Since(start).Milliseconds())
	if err != nil && ctx.Err() == nil {
		return core.NewUserError(core.ExitCodeGeneric, "the interactive session stopped unexpectedly", err.Error(),
			"run `mcli --debug` and check the log file reported by `mcli doctor`", err)
	}
	return nil
}
