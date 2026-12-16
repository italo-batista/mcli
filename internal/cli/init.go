package cli

import (
	"bufio"
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/italo-batista/mcli/internal/core"
)

func (a *App) initCmd() *cobra.Command {
	var plugins string
	var yes bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Choose which CLIs mcli should assist with and install their plugins",
		Example: `  mcli init
  mcli init --plugins docker,kubectl --yes`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runInit(cmd.Context(), plugins, cmd.Flags().Changed("plugins"), yes)
		},
	}
	cmd.Flags().StringVar(&plugins, "plugins", "", "comma-separated plugin names (non-interactive)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

func (a *App) runInit(ctx context.Context, list string, nonInteractive, yes bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ix, err := a.registryClient().FetchIndex(ctx)
	if err != nil {
		return err
	}
	st, err := a.store().ReadState()
	if err != nil {
		return err
	}
	installed := map[string]bool{}
	for _, p := range st.Plugins {
		installed[p.Name] = true
	}
	var names []string
	for _, p := range ix.Plugins {
		names = append(names, p.Name)
	}
	sort.Strings(names)

	var chosen []string
	in := bufio.NewReader(a.In)
	if nonInteractive {
		for _, n := range strings.Split(list, ",") {
			if n = strings.TrimSpace(n); n != "" {
				chosen = append(chosen, n)
			}
		}
	} else {
		if !a.IsTTY() {
			return core.NewUserError(core.ExitCodeUsage, "init needs a terminal to ask which plugins to install", "",
				"run `mcli init --plugins docker,kubectl --yes`", nil)
		}
		_, _ = fmt.Fprintln(a.Out, "Which CLIs should mcli assist you with?")
		var def []string
		for i, n := range names {
			mark := " "
			if installed[n] {
				mark = "x"
				def = append(def, n)
			}
			p, _ := ix.Find(n)
			_, _ = fmt.Fprintf(a.Out, "  [%s] %d) %-10s %s\n", mark, i+1, n, p.Description)
		}
		_, _ = fmt.Fprintf(a.Out, "Enter numbers or names separated by commas [%s]: ", strings.Join(def, ","))
		line, _ := in.ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "" {
			chosen = def
		} else {
			for _, f := range strings.Split(line, ",") {
				f = strings.TrimSpace(f)
				if i, err := strconv.Atoi(f); err == nil && i >= 1 && i <= len(names) {
					f = names[i-1]
				}
				if f != "" {
					chosen = append(chosen, f)
				}
			}
		}
	}
	want := map[string]bool{}
	for _, n := range chosen {
		if _, ok := ix.Find(n); !ok {
			return core.NewUserError(core.ExitCodeNotFound, fmt.Sprintf("plugin %q not found in the registry", n), "",
				"available: "+strings.Join(ix.Similar(n), ", "), nil)
		}
		want[n] = true
	}
	if len(want) == 0 {
		return core.NewUserError(core.ExitCodeUsage, "no plugin selected", "", "select at least one plugin, e.g. `mcli init --plugins docker`", nil)
	}
	var failed []string
	for _, n := range names {
		if !want[n] || installed[n] {
			continue
		}
		if err := a.addFromRegistry(ctx, n, ""); err != nil {
			printError(a.Err, err)
			failed = append(failed, n)
		}
	}
	for _, n := range names {
		if want[n] || !installed[n] {
			continue
		}
		if !yes {
			_, _ = fmt.Fprintf(a.Out, "Remove plugin %s? Your learned history is kept. [y/N]: ", n)
			ans, _ := in.ReadString('\n')
			if a := strings.ToLower(strings.TrimSpace(ans)); a != "y" && a != "yes" {
				continue
			}
		}
		if err := a.store().Remove(n); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(a.Out, "✓ removed %s\n", n)
	}
	for _, n := range names {
		if want[n] && installed[n] {
			_, _ = fmt.Fprintf(a.Out, "✓ %s already installed\n", n)
		}
	}
	if len(failed) > 0 {
		return core.NewUserError(core.ExitCodeGeneric, "some plugins could not be installed: "+strings.Join(failed, ", "), "", "retry with `mcli add plugin <name>`", nil)
	}
	_, _ = fmt.Fprintln(a.Out, "\nReady. Run `mcli` to start the interactive session.")
	return nil
}
