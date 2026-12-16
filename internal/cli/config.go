package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/italo-batista/mcli/internal/config"
	"github.com/italo-batista/mcli/internal/paths"
)

func (a *App) configCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "config",
		Short: "Read and change persistent settings",
		Long: "Settings are stored in config.yaml under the mcli config directory and apply to\n" +
			"new sessions. Keys:\n" + keyHelp(),
	}
	get := &cobra.Command{
		Use:     "get [key]",
		Short:   "Show one setting, or all settings",
		Example: "  mcli config get cache.ttl",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				a.printConfig()
				return nil
			}
			v, err := a.Cfg.Get(args[0])
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(a.Out, v)
			return nil
		},
	}
	set := &cobra.Command{
		Use:     "set <key> <value>",
		Short:   "Validate and persist a setting",
		Example: "  mcli config set cache.ttl 10s\n  mcli config set recommender.model default",
		Args:    cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			return a.setConfig(args[0], args[1])
		},
	}
	list := &cobra.Command{
		Use:   "list",
		Short: "Show all settings (defaults are marked)",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			a.printConfig()
			return nil
		},
	}
	c.AddCommand(get, set, list)
	return c
}

func keyHelp() string {
	s := ""
	for _, k := range config.Keys() {
		s += fmt.Sprintf("  %-18s %s (default %s)\n", k.Name, k.Description, k.Default)
	}
	return s
}

func (a *App) printConfig() {
	for _, kv := range a.Cfg.All() {
		mark := ""
		if kv.IsDefault {
			mark = "  (default)"
		}
		_, _ = fmt.Fprintf(a.Out, "%s = %s%s\n", kv.Key, kv.Value, mark)
	}
}

// setConfig re-reads the file under a lock so concurrent `config set` calls never
// lose each other's changes; on validation errors nothing is written.
func (a *App) setConfig(key, value string) error {
	l, err := paths.Lock(a.Dirs.Config)
	if err != nil {
		return err
	}
	defer func() { _ = l.Unlock() }()
	cfg, err := config.Load(a.Dirs.ConfigFile())
	if err != nil {
		return err
	}
	cfg.ModelValidator = a.Cfg.ModelValidator
	if err := cfg.Set(key, value); err != nil {
		return err
	}
	if err := cfg.Save(a.Dirs.ConfigFile()); err != nil {
		return err
	}
	a.Cfg = cfg
	v, _ := cfg.Get(key)
	a.Logger.Info("config set", "key", key)
	_, _ = fmt.Fprintf(a.Out, "%s = %s\n", key, v)
	return nil
}
