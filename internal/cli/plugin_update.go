package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/registry"
)

func (a *App) updatePluginsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "plugins [name…]",
		Short: "Upgrade installed plugins to the latest compatible version",
		Example: `  mcli update plugins
  mcli update plugins kubectl`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.updatePlugins(cmd.Context(), args)
		},
	}
}

// updatePlugins upgrades each plugin independently (each install is atomic). It keeps
// going after a failure and returns an error when at least one plugin failed.
func (a *App) updatePlugins(ctx context.Context, names []string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	st, err := a.store().ReadState()
	if err != nil {
		return err
	}
	if len(names) == 0 {
		for _, p := range st.Plugins {
			names = append(names, p.Name)
		}
	}
	if len(names) == 0 {
		_, _ = fmt.Fprintln(a.Out, "No plugins installed — run `mcli init` first.")
		return nil
	}
	c := a.registryClient()
	ix, err := c.FetchIndex(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, name := range names {
		cur, ok := st.Find(name)
		if !ok {
			failed = append(failed, core.NewUserError(core.ExitCodeNotFound, fmt.Sprintf("plugin %q is not installed", name), "", "install it with `mcli add plugin "+name+"`", nil))
			_, _ = fmt.Fprintf(a.Err, "✗ %s: not installed\n", name)
			continue
		}
		_, v, err := ix.Select(name, "")
		if err != nil {
			if cur.Source == "file" {
				_, _ = fmt.Fprintf(a.Out, "- %s %s: installed from a file and not in the registry, skipped\n", name, cur.Version)
				continue
			}
			failed = append(failed, err)
			_, _ = fmt.Fprintf(a.Err, "✗ %s: %s\n", name, err)
			continue
		}
		if registry.CompareVersions(v.Version, cur.Version) <= 0 {
			_, _ = fmt.Fprintf(a.Out, "= %s %s is up to date\n", name, cur.Version)
			continue
		}
		b, err := c.Download(ctx, v)
		if err == nil {
			_, err = a.store().Install(b, v.SHA256, &registry.Expect{Name: name, Version: v.Version, PluginAPIVersion: v.PluginAPIVersion}, "registry")
		}
		if err != nil {
			failed = append(failed, err)
			_, _ = fmt.Fprintf(a.Err, "✗ %s: %s (kept %s)\n", name, err, cur.Version)
			continue
		}
		_, _ = fmt.Fprintf(a.Out, "✓ %s %s → %s\n", name, cur.Version, v.Version)
		a.Logger.Info("plugin updated", "plugin", name, "from", cur.Version, "to", v.Version)
	}
	switch len(failed) {
	case 0:
		return nil
	case 1:
		return failed[0]
	default:
		return core.NewUserError(core.ExitCodeOf(failed[len(failed)-1]), fmt.Sprintf("%d plugins failed to update", len(failed)),
			errors.Join(failed...).Error(), "the other plugins were updated; failed ones keep their previous version", nil)
	}
}
