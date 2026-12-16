package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

// pluginRow is one line of `mcli list plugins`.
type pluginRow struct {
	Name        string `json:"name"`
	Installed   string `json:"installed,omitempty"`
	Latest      string `json:"latest,omitempty"`
	Active      bool   `json:"active"`
	BinaryFound bool   `json:"binary_found"`
	Description string `json:"description,omitempty"`
}

type pluginList struct {
	Plugins       []pluginRow `json:"plugins"`
	RegistryStale bool        `json:"registry_stale"`
	IndexFetched  time.Time   `json:"index_fetched_at,omitempty"`
	RegistryError string      `json:"registry_error,omitempty"`
}

func (a *App) listPluginsCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "plugins",
		Aliases: []string{"plugin"},
		Short:   "List installed plugins and plugins available in the registry",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			l, err := a.collectPlugins(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				enc := json.NewEncoder(a.Out)
				enc.SetIndent("", "  ")
				return enc.Encode(l)
			}
			a.printPlugins(l)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

// collectPlugins merges installed state with the registry index. When the registry is
// unreachable it falls back to the cached index and marks the result stale (exit 0).
func (a *App) collectPlugins(ctx context.Context) (pluginList, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var out pluginList
	st, err := a.store().ReadState()
	if err != nil {
		return out, err
	}
	c := a.registryClient()
	ix, ferr := c.FetchIndex(ctx)
	if ferr != nil {
		out.RegistryStale = true
		out.RegistryError = ferr.Error()
		if cached, at, cerr := c.CachedIndex(); cerr == nil {
			ix, out.IndexFetched = cached, at
		}
	}
	binaries := map[string]string{}
	loaded, _ := a.store().LoadActive(a.Runner)
	for _, p := range loaded {
		binaries[p.Name()] = p.Binary()
	}
	rows := map[string]*pluginRow{}
	for _, p := range st.Plugins {
		bin := binaries[p.Name]
		if bin == "" {
			bin = p.Name
		}
		_, lerr := a.Runner.LookPath(bin)
		rows[p.Name] = &pluginRow{Name: p.Name, Installed: p.Version, Active: p.Active, BinaryFound: lerr == nil}
	}
	if ix != nil {
		for _, p := range ix.Plugins {
			r, ok := rows[p.Name]
			if !ok {
				r = &pluginRow{Name: p.Name}
				rows[p.Name] = r
			}
			r.Description = p.Description
			if _, v, err := ix.Select(p.Name, ""); err == nil {
				r.Latest = v.Version
			}
		}
	}
	for _, r := range rows {
		out.Plugins = append(out.Plugins, *r)
	}
	sort.Slice(out.Plugins, func(i, j int) bool { return out.Plugins[i].Name < out.Plugins[j].Name })
	return out, nil
}

func (a *App) printPlugins(l pluginList) {
	if l.RegistryStale {
		msg := "! registry unreachable — available plugins could not be fetched"
		if !l.IndexFetched.IsZero() {
			msg += fmt.Sprintf(" (showing cached list from %s)", l.IndexFetched.Local().Format(time.RFC822))
		}
		_, _ = fmt.Fprintln(a.Err, msg)
	}
	tw := tabwriter.NewWriter(a.Out, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tSTATUS\tINSTALLED\tLATEST\tDESCRIPTION")
	for _, r := range l.Plugins {
		status := "available"
		switch {
		case r.Installed != "" && !r.Active:
			status = "inactive"
		case r.Installed != "" && !r.BinaryFound:
			status = "active (binary missing)"
		case r.Installed != "":
			status = "active"
		}
		latest := r.Latest
		if latest == "" {
			latest = "-"
		} else if r.Installed != "" && r.Installed != r.Latest {
			latest += " ↑"
		}
		inst := r.Installed
		if inst == "" {
			inst = "-"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", r.Name, status, inst, latest, r.Description)
	}
	_ = tw.Flush()
	if len(l.Plugins) == 0 {
		_, _ = fmt.Fprintln(a.Out, "no plugins installed or available")
	}
}
