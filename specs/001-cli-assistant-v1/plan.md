# Implementation Plan: mcli v1 — Interactive CLI Assistant

**Branch**: `001-cli-assistant-v1` | **Date**: 2026-12-16 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/001-cli-assistant-v1/spec.md`

## Summary

mcli is a single static Go binary that opens its own inline REPL (bubbletea) where users run
`docker`/`kubectl` (and any shell command) and receive real-time completions and post-command
suggestions. Tool knowledge comes from declarative JSON plugin packages downloaded from a static
remote registry (GitHub Releases), verified by SHA-256 and `plugin_api_version`. Live entities
(containers, pods, namespaces…) are discovered by plugin-declared probes executed with argv,
cached with short TTL and refreshed asynchronously. Ranking is done by the `default`
`RecommenderStrategy`: contextual first-order Markov transitions (public priors from the offline
`training/` pipeline + locally learned, sanitized counts) + BM25 lexical scoring + deterministic
failure-state boosts. Commands run in a PTY so interactive programs work and output tails can be
inspected for error signals. Distribution via GoReleaser + Homebrew tap. See [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.27 (toolchain pinned in `go.mod`); Python 3.12 for `training/` only

**Primary Dependencies**: `spf13/cobra`, `charmbracelet/bubbletea` + `lipgloss`, `creack/pty`,
`muesli/cancelreader`, `golang.org/x/term`, `golang.org/x/sync/singleflight`,
`golang.org/x/mod/semver`, `go.yaml.in/yaml/v3`. Stdlib for HTTP, JSON, slog, regexp (RE2).
Training: `uv`, `ruff`, `pytest` (stdlib-only scripts).

**Storage**: Local files under XDG dirs (JSON/JSONL/YAML), atomic writes + `flock` (R8). No DB.

**Testing**: `go test -race`, table-driven unit tests, fake `Runner`, compiled fake CLIs
(`internal/testutil/fakecli`), `httptest` registry, bubbletea model tests, recommender offline
evaluation (Hit@3). `pytest` for training.

**Target Platform**: macOS (arm64, amd64) and Linux (amd64, arm64) terminals. Windows out of scope.

**Project Type**: CLI (single binary) + offline data pipeline + static registry content.

**Performance Goals**: completion p95 < 50 ms per keystroke (target < 5 ms compute);
post-command suggestions p95 < 300 ms after output end; startup to prompt < 150 ms with 2 plugins.

**Constraints**: offline-capable after install; no LLM/paid API; no network except registry on
explicit commands; probe timeout 1.5 s default; TTL 5 s default; binary < 20 MB; RSS < 60 MB.

**Scale/Scope**: 2 official plugins (docker, kubectl), catalogs of ~100–300 commands/templates each;
up to 500 entities per kind; history ≤ 10 000 records.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Gate | Status |
|-----------|------|--------|
| I Zero LLM, local | Ranking = Markov + BM25 + rules in Go; network only in registry client invoked by `init/add/update/list` | ✅ PASS |
| II Single Go binary + Homebrew | `CGO_ENABLED=0`, GoReleaser 4 targets, brew tap; Python only in `training/` emitting JSON | ✅ PASS |
| III Interfaces & modules | `core.CLIPlugin`, `EntityProbe`, `Runner`, `RecommenderStrategy` (+ registry by name), `MetricsProvider` (reserved); tool logic only in plugin JSON; versioned `plugin_api_version`, `schema_version` | ✅ PASS |
| IV Registry security & privacy | Declarative JSON only, probes argv[0]==binary without shell, SHA-256 + semver API check, atomic install, sanitizer before persist, `0600/0700` | ✅ PASS |
| V Responsiveness & safety | Non-blocking cache + singleflight async refresh + timeouts; accept fills line only; PTY passthrough + terminal restore | ✅ PASS |
| VI Reproducible builds | pinned toolchain/go.sum/uv.lock/goreleaser config; README bootstrap; no network service ⇒ container/K8s clauses N/A | ✅ PASS |
| VII CI/CD & release | `ci.yml` gates (fmt, lint, vet, race tests, govulncheck, cross-build, goreleaser check, seed validation, ruff/pytest); `VERSION` + `CHANGELOG.md`; checksummed artifacts | ✅ PASS |
| VIII Observability (local) | slog JSON rotated log, local counters/histograms, `mcli doctor`; nothing transmitted; Prometheus N/A (no service) | ✅ PASS |
| IX Actionable failures | Error type with what/cause/next-step + documented exit codes; release/registry workflows fail loudly (GitHub notifications); alert rules N/A (no service) | ✅ PASS |
| X Testing & bug-hunt | Fakes for Runner/registry/CLIs; no real daemon/cluster/network/LLM in CI; `-race`; bug-hunt task recorded before done | ✅ PASS |
| XI Standards & docs | gofmt/goimports, golangci-lint, ruff; doc comments on contracts; `docs/architecture/v0.1.0.md`; PR template | ✅ PASS |

**System qualities**: Simplicity (single binary, plugins as data, no DB); Modularity (core ports,
strategy registry); Security (declarative plugins, checksums, RE2, argv exec, sanitization);
Trust (verified installs, traceable releases); Observability (local log + metrics + doctor);
Testability (ports + fakes + model tests); Resiliency (timeouts, stale cache, atomic writes,
graceful degradation); Performance (in-memory ranking, non-blocking completions); Scalability
(new tools = new package, new models = new strategy; N/A for traffic); Human Factors (ghost text,
no auto-exec, actionable errors, TTY restore, quickstart).

**Post-design re-check (after Phase 1)**: ✅ PASS — contracts keep tool knowledge in packages and
ranking behind `RecommenderStrategy`; no new deviations introduced.

## Project Structure

### Documentation (this feature)

```text
specs/001-cli-assistant-v1/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── go-interfaces.md
│   ├── cli-commands.md
│   ├── plugin-package.md
│   └── local-files.md
├── checklists/
└── tasks.md             # /speckit-tasks
```

### Source Code (repository root)

```text
cmd/mcli/main.go                 # wires cobra root; version via ldflags
internal/
├── cli/                         # cobra commands: root(shell), init, add, list, update, remove,
│                                #   config, history, doctor, version; exit-code mapping
├── core/                        # interfaces (CLIPlugin, EntityProbe, Runner, RecommenderStrategy,
│                                #   MetricsProvider, SessionView) + domain types + errors
├── paths/                       # XDG/MCLI_HOME resolution, atomic write, flock
├── config/                      # config.yaml load/save, key registry + validators
├── plugin/                      # declarative package decode/validate → core.CLIPlugin;
│   ├── jsonpath/                #   minimal path language
│   └── catalog/                 #   line tokenizer, catalog walk, signature, completion context
├── registry/                    # index fetch (http/file), version select, verify, atomic install,
│                                #   installed.json, index cache
├── entities/                    # cache + TTL + singleflight async refresh + probe error classes
├── exec/                        # Runner (os/exec), PTY exec command for bubbletea, routing
├── history/                     # sanitizer, history.jsonl store
├── recommender/                 # strategy registry (Register/New/Names)
│   └── defaultmodel/            # Markov + BM25 + failure boost, profile.json merge-flush
├── shell/                       # bubbletea model: input, ghost text, dropdown, suggestions panel,
│                                #   built-ins, notices, key bindings
├── telemetry/                   # slog setup + rotation, local counters/histograms, metrics.json
└── testutil/fakecli/            # fake docker/kubectl driven by FAKECLI_SCENARIO fixtures
tools/registry-build/            # builds dist packages + index.json with sha256
registry-seed/
├── README.md, schema/plugin-package.schema.json
└── plugins/{docker,kubectl}/{plugin.json,priors.json}
training/
├── pyproject.toml, uv.lock, README.md
├── data/workflows/{docker,kubectl}/*.txt
├── mcli_training/{normalize,priors,export,fetch_tldr}.py
└── tests/
packaging/homebrew/mcli.rb.tmpl
.goreleaser.yaml  .golangci.yml  .github/workflows/{ci,release,registry}.yml
.github/pull_request_template.md
VERSION  CHANGELOG.md  README.md  docs/architecture/v0.1.0.md
```

**Structure Decision**: Single Go module at repo root with `internal/` packages mirroring the
user-requested layout (`shell`, `core`, `registry`, `entities`, `recommender`, `config`), plus
`plugin`, `exec`, `history`, `telemetry`, `paths` to keep each concern single-purpose. Commands
live in `internal/cli` (thin) with `cmd/mcli` as entrypoint so command wiring is testable.
Non-Go assets live in `registry-seed/`, `training/`, `packaging/`. User-requested
`~/.config/<app>/plugins` is mapped to the XDG data dir (`~/.local/share/mcli/plugins`) as allowed
("ou XDG equivalente"), keeping config separate from downloaded data.

## Phase Outputs

- Phase 0: [research.md](research.md) — R1–R16, no open NEEDS CLARIFICATION.
- Phase 1: [data-model.md](data-model.md), [contracts/](contracts/), [quickstart.md](quickstart.md).

## Complexity Tracking

No constitution violations. Clauses scoped to long-running network services (containers, K8s
manifests, Prometheus `/metrics`, alert rules) are not applicable: v1 has no such service (the
registry is static release assets).
