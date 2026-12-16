// Package cli wires the mcli command tree (cobra) to the internal packages.
package cli

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/italo-batista/mcli/internal/config"
	"github.com/italo-batista/mcli/internal/core"
	mexec "github.com/italo-batista/mcli/internal/exec"
	"github.com/italo-batista/mcli/internal/paths"
	"github.com/italo-batista/mcli/internal/recommender"
	_ "github.com/italo-batista/mcli/internal/recommender/defaultmodel" // registers "default"
	"github.com/italo-batista/mcli/internal/registry"
	"github.com/italo-batista/mcli/internal/telemetry"
)

// BuildInfo carries version metadata injected at build time.
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

// App holds the dependencies shared by all commands. Tests construct it directly
// to inject fakes (HTTP client, runner, streams).
type App struct {
	Info   BuildInfo
	Out    io.Writer
	Err    io.Writer
	In     io.Reader
	IsTTY  func() bool
	Runner core.Runner
	HTTP   *http.Client

	Dirs   paths.Dirs
	Cfg    *config.Config
	Logger *slog.Logger

	home     string
	debug    bool
	closeLog io.Closer
}

// NewApp returns an App bound to the process streams.
func NewApp(info BuildInfo) *App {
	return &App{
		Info: info, Out: os.Stdout, Err: os.Stderr, In: os.Stdin,
		IsTTY: func() bool {
			return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
		},
		Runner: mexec.Runner{},
	}
}

// setup resolves directories, configuration and logging. It runs before every command.
func (a *App) setup() error {
	if a.home != "" {
		a.Dirs = paths.Under(a.home)
	} else {
		d, err := paths.Resolve()
		if err != nil {
			return err
		}
		a.Dirs = d
	}
	if err := a.Dirs.Ensure(); err != nil {
		return core.NewUserError(core.ExitCodeGeneric, "cannot create mcli directories", err.Error(), "check permissions of your home directory", err)
	}
	cfg, err := config.Load(a.Dirs.ConfigFile())
	if err != nil {
		return err
	}
	cfg.ModelValidator = func(name string) error {
		if !recommender.Has(name) {
			return fmt.Errorf("unknown model; available models: %v", recommender.Names())
		}
		return nil
	}
	a.Cfg = cfg
	a.Logger, a.closeLog = telemetry.NewLogger(telemetry.LogOptions{Path: a.Dirs.LogFile(), Debug: a.debug})
	return nil
}

func (a *App) teardown() {
	if a.Dirs.State != "" {
		if err := telemetry.Default.MergeInto(a.Dirs.MetricsFile()); err != nil && a.Logger != nil {
			a.Logger.Warn("metrics merge failed", "err", err)
		}
	}
	if a.closeLog != nil {
		_ = a.closeLog.Close()
	}
}

func (a *App) registryClient() *registry.Client {
	c := registry.NewClient(a.Cfg.RegistryURL(), a.Dirs)
	if a.HTTP != nil {
		c.HTTP = a.HTTP
	}
	return c
}

func (a *App) store() *registry.Store { return registry.NewStore(a.Dirs) }

// NewRootCmd builds the command tree.
func NewRootCmd(a *App) *cobra.Command {
	root := &cobra.Command{
		Use:   "mcli",
		Short: "Interactive assistant for docker, kubectl and other CLIs — no LLM, fully local",
		Long: `mcli opens an interactive session where you run docker/kubectl (or any shell command)
and get real-time completions and next-command suggestions based on your live
containers/pods and your own workflow. Everything runs locally; no LLM is used.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		PersistentPreRunE: func(*cobra.Command, []string) error {
			return a.setup()
		},
		PersistentPostRun: func(*cobra.Command, []string) { a.teardown() },
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runShell(cmd.Context())
		},
	}
	root.SetOut(a.Out)
	root.SetErr(a.Err)
	root.SetIn(a.In)
	root.PersistentFlags().BoolVar(&a.debug, "debug", false, "verbose logging to the local log file")
	root.PersistentFlags().StringVar(&a.home, "home", os.Getenv("MCLI_HOME"), "base directory for mcli data (default: XDG directories)")

	add := &cobra.Command{Use: "add", Short: "Add things (plugins)"}
	add.AddCommand(a.addPluginCmd())
	list := &cobra.Command{Use: "list", Short: "List things (plugins)"}
	list.AddCommand(a.listPluginsCmd())
	update := &cobra.Command{Use: "update", Short: "Update things (plugins)"}
	update.AddCommand(a.updatePluginsCmd())
	remove := &cobra.Command{Use: "remove", Short: "Remove things (plugins)"}
	remove.AddCommand(a.removePluginCmd())

	root.AddCommand(a.shellCmd(), a.initCmd(), add, list, update, remove,
		a.configCmd(), a.historyCmd(), a.doctorCmd(), a.versionCmd())
	return root
}

// Execute runs mcli and returns the process exit code.
func Execute(info BuildInfo) int {
	return Run(NewApp(info), os.Args[1:])
}

// Run executes args against app and returns the exit code (used by tests).
func Run(a *App, args []string) int {
	start := time.Now()
	root := NewRootCmd(a)
	root.SetArgs(args)
	err := root.Execute()
	if err != nil {
		printError(a.Err, err)
		if a.Logger != nil {
			a.Logger.Error("command failed", "args_count", len(args), "err", err.Error(), "duration_ms", time.Since(start).Milliseconds())
		}
		var ue *core.UserError
		if !errors.As(err, &ue) && isUsageError(err) {
			return core.ExitCodeUsage
		}
	}
	return core.ExitCodeOf(err)
}

func isUsageError(err error) bool {
	msg := err.Error()
	for _, p := range []string{"unknown command", "unknown flag", "accepts ", "requires at least", "invalid argument", "unknown shorthand"} {
		if strings.Contains(msg, p) {
			return true
		}
	}
	return false
}

func printError(w io.Writer, err error) {
	_, _ = fmt.Fprintf(w, "✗ %s\n", err.Error())
	if strings.Contains(err.Error(), "unknown shorthand flag") {
		_, _ = fmt.Fprintln(w, "  → values that start with '-' must follow `--`, e.g. `mcli config set probe.timeout -- -1s`")
	}
}
