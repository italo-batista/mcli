package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/telemetry"
)

// Check is one doctor finding.
type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok | warn | fail
	Detail string `json:"detail"`
	Next   string `json:"next,omitempty"`
}

// DoctorReport is the output of `mcli doctor --json`.
type DoctorReport struct {
	Version string            `json:"version"`
	Paths   map[string]string `json:"paths"`
	Checks  []Check           `json:"checks"`
	Metrics []MetricSummary   `json:"metrics"`
}

// MetricSummary condenses a latency histogram of the local metrics file.
type MetricSummary struct {
	Component string  `json:"component"`
	Operation string  `json:"operation"`
	Provider  string  `json:"provider,omitempty"`
	Status    string  `json:"status,omitempty"`
	Count     uint64  `json:"count"`
	P50MS     float64 `json:"p50_ms"`
	P95MS     float64 `json:"p95_ms"`
}

func (a *App) doctorCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check configuration, plugins, target binaries and entity discovery",
		Long: "Runs local health checks: configuration, installed plugin integrity, target binaries\n" +
			"on PATH and a dry run of every entity probe (read-only commands, bounded by\n" +
			"probe.timeout). Shows a summary of local metrics. Nothing leaves your machine.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			r := a.doctor(ctx)
			if asJSON {
				enc := json.NewEncoder(a.Out)
				enc.SetIndent("", "  ")
				if err := enc.Encode(r); err != nil {
					return err
				}
			} else {
				a.printDoctor(r)
			}
			for _, c := range r.Checks {
				if c.Status == "fail" {
					return core.NewUserError(core.ExitCodeGeneric, "some checks failed", "", "see the ✗ lines above", nil)
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func (a *App) doctor(ctx context.Context) DoctorReport {
	r := DoctorReport{Version: a.Info.Version, Paths: map[string]string{
		"config": a.Dirs.ConfigFile(), "data": a.Dirs.Data, "log": a.Dirs.LogFile(), "metrics": a.Dirs.MetricsFile(),
	}}
	add := func(name, status, detail, next string) {
		r.Checks = append(r.Checks, Check{Name: name, Status: status, Detail: detail, Next: next})
	}
	add("config", "ok", fmt.Sprintf("model=%s ttl=%s timeout=%s", a.Cfg.Model(), a.Cfg.CacheTTL(), a.Cfg.ProbeTimeout()), "")

	loaded, errs := a.store().LoadActive(a.Runner)
	for _, err := range errs {
		add("plugin", "fail", err.Error(), "reinstall with `mcli add plugin <name>`")
	}
	if len(loaded) == 0 && len(errs) == 0 {
		add("plugins", "warn", "no plugins installed", "run `mcli init`")
	}
	for _, p := range loaded {
		add("plugin "+p.Name(), "ok", fmt.Sprintf("%s verified (sha256)", p.Version()), "")
		if _, err := a.Runner.LookPath(p.Binary()); err != nil {
			add("binary "+p.Binary(), "warn", "not found on PATH; live entities disabled", "install "+p.Binary()+" or fix PATH")
			continue
		}
		add("binary "+p.Binary(), "ok", "found on PATH", "")
		a.dryRunProbes(ctx, p, add)
	}

	if snap, err := telemetry.LoadSnapshot(a.Dirs.MetricsFile()); err == nil {
		for _, h := range snap.Histograms {
			r.Metrics = append(r.Metrics, MetricSummary{Component: h.Component, Operation: h.Operation, Provider: h.Provider,
				Status: h.Status, Count: h.Count, P50MS: h.Quantile(0.5), P95MS: h.Quantile(0.95)})
		}
	}
	return r
}

func (a *App) dryRunProbes(ctx context.Context, p *plugin.Plugin, add func(name, status, detail, next string)) {
	scope := ""
	for _, pr := range p.ContextProbes() {
		c, cancel := context.WithTimeout(ctx, a.Cfg.ProbeTimeout())
		ents, err := pr.Discover(c, "")
		cancel()
		a.reportProbe(p.Name(), string(pr.Kind()), ents, err, add)
		for _, e := range ents {
			if ns := e.Attrs["namespace"]; ns != "" && scope == "" {
				scope = ns
			}
		}
	}
	for _, pr := range p.Probes() {
		s := ""
		if pr.Scoped() {
			s = scope
		}
		c, cancel := context.WithTimeout(ctx, a.Cfg.ProbeTimeout())
		start := time.Now()
		ents, err := pr.Discover(c, s)
		cancel()
		telemetry.Default.Record("doctor", "probe", p.Name()+"/"+string(pr.Kind()), statusOf(err), time.Since(start))
		a.reportProbe(p.Name(), string(pr.Kind()), ents, err, add)
	}
}

func statusOf(err error) string {
	if err == nil {
		return "ok"
	}
	var pe *core.ProbeError
	if errors.As(err, &pe) {
		return string(pe.Class)
	}
	return "error"
}

func (a *App) reportProbe(plugin, kind string, ents []core.Entity, err error, add func(name, status, detail, next string)) {
	name := fmt.Sprintf("probe %s/%s", plugin, kind)
	if err != nil {
		var pe *core.ProbeError
		if errors.As(err, &pe) {
			add(name, "warn", pe.Notice(), "suggestions keep working without live names")
			return
		}
		add(name, "warn", err.Error(), "")
		return
	}
	failing := 0
	for _, e := range ents {
		if e.Failing {
			failing++
		}
	}
	add(name, "ok", fmt.Sprintf("%d found, %d failing", len(ents), failing), "")
}

func (a *App) printDoctor(r DoctorReport) {
	icons := map[string]string{"ok": "✓", "warn": "!", "fail": "✗"}
	_, _ = fmt.Fprintf(a.Out, "mcli %s\n", r.Version)
	for _, c := range r.Checks {
		_, _ = fmt.Fprintf(a.Out, "%s %-28s %s\n", icons[c.Status], c.Name, c.Detail)
		if c.Next != "" && c.Status != "ok" {
			_, _ = fmt.Fprintf(a.Out, "  → %s\n", c.Next)
		}
	}
	_, _ = fmt.Fprintf(a.Out, "\nfiles: config %s · log %s · metrics %s\n", r.Paths["config"], r.Paths["log"], r.Paths["metrics"])
	if len(r.Metrics) > 0 {
		_, _ = fmt.Fprintln(a.Out, "\nlocal latency (all sessions):")
		for _, m := range r.Metrics {
			_, _ = fmt.Fprintf(a.Out, "  %-12s %-14s %-22s %-12s n=%-6d p50=%.1fms p95=%.1fms\n", m.Component, m.Operation, m.Provider, m.Status, m.Count, m.P50MS, m.P95MS)
		}
	}
}
