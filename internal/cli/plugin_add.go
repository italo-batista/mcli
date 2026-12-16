package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/registry"
)

func (a *App) addPluginCmd() *cobra.Command {
	var file, sha string
	cmd := &cobra.Command{
		Use:   "plugin <name>[@version]",
		Short: "Install or upgrade a plugin from the registry (or a local verified file)",
		Example: `  mcli add plugin kubectl
  mcli add plugin docker@1.0.0
  mcli add plugin --file ./kubectl-1.0.0.json --sha256 <hex>`,
		Args: func(cmd *cobra.Command, args []string) error {
			if file != "" {
				return cobra.NoArgs(cmd, args)
			}
			return cobra.ExactArgs(1)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if file != "" {
				return a.addFromFile(file, sha)
			}
			name, version, _ := strings.Cut(args[0], "@")
			return a.addFromRegistry(cmd.Context(), name, version)
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "install a local package file instead of downloading")
	cmd.Flags().StringVar(&sha, "sha256", "", "expected SHA-256 of --file (required with --file)")
	return cmd
}

func (a *App) addFromRegistry(ctx context.Context, name, version string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	c := a.registryClient()
	ix, err := c.FetchIndex(ctx)
	if err != nil {
		return err
	}
	_, v, err := ix.Select(name, version)
	if err != nil {
		return err
	}
	b, err := c.Download(ctx, v)
	if err != nil {
		return err
	}
	pkg, err := a.store().Install(b, v.SHA256, &registry.Expect{Name: name, Version: v.Version, PluginAPIVersion: v.PluginAPIVersion}, "registry")
	if err != nil {
		return err
	}
	a.reportInstalled(pkg, v.SHA256)
	return nil
}

func (a *App) addFromFile(file, sha string) error {
	if sha == "" {
		return core.NewUserError(core.ExitCodeUsage, "--sha256 is required with --file", "",
			"compute it with `shasum -a 256 "+file+"` from a trusted source", nil)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return core.NewUserError(core.ExitCodeNotFound, "cannot read package file", err.Error(), "check the path", err)
	}
	if len(b) > registry.MaxDownload {
		return core.NewUserError(core.ExitCodeVerification, "package file too large", "", "", nil)
	}
	pkg, err := a.store().Install(b, sha, nil, "file")
	if err != nil {
		return err
	}
	a.reportInstalled(pkg, sha)
	return nil
}

// reportInstalled prints the installed version, the commands its probes will run
// (FR-007) and a warning when the target binary is missing (FR-005b).
func (a *App) reportInstalled(pkg *plugin.Package, sha string) {
	_, _ = fmt.Fprintf(a.Out, "✓ installed %s %s (sha256 %s…)\n", pkg.Name, pkg.Version, strings.ToLower(sha)[:12])
	_, _ = fmt.Fprintln(a.Out, "  to discover live entities it will run (no shell, read-only):")
	seen := map[string]bool{}
	for _, list := range [][]plugin.ProbeDef{pkg.ContextProbes, pkg.Probes} {
		for _, p := range list {
			line := strings.Join(p.Argv, " ")
			if !seen[line] {
				seen[line] = true
				_, _ = fmt.Fprintf(a.Out, "    %s\n", line)
			}
		}
	}
	if _, err := a.Runner.LookPath(pkg.Binary); err != nil {
		_, _ = fmt.Fprintf(a.Err, "! %s is not on your PATH — the plugin is installed, but live %s names stay disabled until it is available.\n", pkg.Binary, pkg.Name)
	}
	if a.Logger != nil {
		a.Logger.Info("plugin installed", "plugin", pkg.Name, "version", pkg.Version)
	}
}
