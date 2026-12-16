# Phase 0 Research: mcli v1

All Technical Context unknowns are resolved below. Format: Decision / Rationale / Alternatives.

## R1. Language, toolchain, module

- **Decision**: Go 1.27 (pinned via `go.mod` `go` + `toolchain` directives), module
  `github.com/italo-batista/mcli`, binary `mcli`, `CGO_ENABLED=0`.
- **Rationale**: Constitution II (single static binary). Go cross-compiles to all four targets
  without CGO.
- **Alternatives**: Rust (rejected: user decision is Go); CGO SQLite (rejected: breaks static
  cross-compilation).

## R2. CLI framework

- **Decision**: `spf13/cobra` for administrative commands; root command with no args starts the
  session. Verb-noun subcommands: `init`, `shell`, `add plugin`, `list plugins`,
  `update plugins`, `remove plugin`, `config get|set|list`, `history clear`, `doctor`, `version`.
- **Rationale**: De-facto standard, testable (`cmd.SetArgs`, `SetOut`), generates shell
  completion/help for free.
- **Alternatives**: `urfave/cli` (fine but less common), stdlib `flag` (too much glue).

## R3. Interactive session (REPL/TUI) library

- **Decision**: `charmbracelet/bubbletea` in **inline mode** (no alt-screen) with a custom input
  component (line editor + ghost text + dropdown + numbered post-command suggestions), styled with
  `charmbracelet/lipgloss`. Child commands run via `tea.Exec` (suspends the program and releases
  the terminal), which is the hook for TTY passthrough (R4).
- **Rationale**: Actively maintained, Elm-style model is unit-testable (pure `Update`), and
  `teatest` allows golden tests of key handling. `tea.Exec` solves the "hand the terminal to a
  child and restore it" problem (Constitution V, FR-014).
- **Alternatives**: `c-bata/go-prompt` (unmaintained; known terminal-restore bugs);
  `reeflective/readline` (good completion menus, but weaker testing story and no built-in
  suspend/exec); `chzyer/readline` (no ghost text/dropdown).

## R4. Executing target commands with TTY passthrough + output capture

- **Decision**: Every executed command runs as a child process attached to a **pseudo-terminal**
  (`creack/pty`, pure Go on darwin/linux) inside a `tea.ExecCommand` implementation:
  stdin is put in raw mode and copied to the PTY through a cancelable reader
  (`muesli/cancelreader`), PTY output is copied to stdout and into a bounded ring buffer
  (last 64 KiB) for error/context extractors, `SIGWINCH` is forwarded, and `SIGINT`/Ctrl-C reach the
  child through the PTY line discipline (the session ignores them while a child runs). On exit the
  terminal mode is restored by bubbletea.
  - Plugin commands are executed with an argv (`exec.Command(bin, args...)`) after shell-word
    splitting (`mattn/go-shellwords` / `google/shlex`-style split implemented in-house); lines
    containing shell operators (`|`, `>`, `&&`, `;`, `$(`) and non-plugin commands are executed as
    `$SHELL -c <line>` (transparent passthrough, FR-015a).
- **Rationale**: A PTY gives the child a real terminal (colors, `-it`, `-f` work) while still letting
  mcli read the output for failure extraction — the alternative of plain `os.Stdout` inheritance
  cannot capture output, and pipes break `-it`. The cancelable reader avoids the classic bug where a
  leftover stdin-copy goroutine steals the next keystroke.
- **Alternatives**: Inherit stdio without capture (rejected: no output-based extraction);
  pipes (rejected: breaks interactive programs and colors); classify interactive commands in the
  catalog and switch modes (rejected: fragile, two code paths).

## R5. Plugin package format

- **Decision**: A plugin package is **one JSON document** (`<name>-<version>.json`) decoded
  strictly (unknown fields rejected) and checked by a Go `Validate()` pass
  (`plugin_api_version: 1`); a JSON Schema is published for plugin authors' editors only. It contains metadata, the command
  catalog, probe definitions, failure rules, error extractors (regex), and prior transitions.
  Authoring source in `registry-seed/plugins/<name>/` (JSON) is assembled by a Go tool
  (`tools/registry-build`) that merges `priors.json` from `training/` and writes the package and
  index with SHA-256.
- **Rationale**: Single file ⇒ single checksum, trivially atomic install (write temp + rename),
  no archive-extraction attack surface (zip-slip), stdlib-only parsing.
- **Alternatives**: tar.gz bundles (rejected: extraction risks, more code); YAML (rejected:
  extra dependency for no runtime gain; JSON Schema tooling is stronger for JSON).

## R6. Probe output parsing (declarative, no code)

- **Decision**: Probes declare `argv`, `format` (`json`, `jsonl`, `lines`), an `items` path and
  `fields` paths using a minimal path language (`a.b`, `a[].b`, `a[0].b`) implemented in-house,
  or a Go RE2 regex with named groups for `lines`. Failure rules are predicates over extracted
  fields: `equals`, `in`, `matches` (RE2).
- **Rationale**: Enough for `docker ps --format json` (JSON lines), `kubectl get pods -o json`
  (`items[]`), `kubectl config view --minify -o json`. RE2 guarantees linear time (no ReDoS from
  remote manifests). In-house path language ≈ 100 lines vs. a JSONPath dependency with
  eval features we must not allow.
- **Alternatives**: full JSONPath (`ohler55/ojg`; rejected: larger surface, filter expressions);
  CEL/expr engines (rejected: executable logic from remote data violates Principle IV spirit).

## R7. Registry protocol

- **Decision**: Static `index.json` over HTTPS (default
  `https://github.com/italo-batista/mcli/releases/download/registry/index.json`,
  configurable `registry.url`). Index schema: `schema_version`, `plugins[].name`, `description`,
  `versions[] {version, plugin_api_version, url, sha256, size}`. Relative `url`s resolve against
  the index URL. Client: `net/http` with 10 s timeout, 5 MiB size cap, HTTPS required except
  `http://localhost`/`127.0.0.1` (tests) and `file://` (local mirrors). Version selection: highest
  semver whose `plugin_api_version` major equals the binary's supported major
  (`golang.org/x/mod/semver`). Last fetched index cached in `$XDG_CACHE_HOME/mcli/index.json` for
  `list plugins` offline display (marked stale).
- **Rationale**: Zero infrastructure (GitHub Releases), no service to operate (Constitution VI/IX
  network-service clauses not triggered).
- **Alternatives**: OCI registry (overkill); signed index with minisign (deferred to v2; noted as a
  follow-up; HTTPS + checksum satisfies Principle IV for v1).

## R8. Local storage & concurrency

- **Decision**: XDG directories (also on macOS, CLI convention), overridable by `MCLI_HOME`:
  - config: `~/.config/mcli/config.yaml`
  - data: `~/.local/share/mcli/plugins/<name>.json`, `installed.json`, `profile.json`,
    `history.jsonl`
  - state: `~/.local/state/mcli/mcli.log`, `metrics.json`
  - cache: `~/.cache/mcli/index.json`
  Writes are atomic (temp file + `fsync` + `rename`), dirs `0700`, files `0600`. Cross-process
  safety via advisory `flock` on `<dir>/.lock` (`syscall.Flock`, darwin/linux). The recommender's
  profile is merged, not overwritten: each session accumulates a delta in memory and flushes it
  every 30 s and on exit by lock → read → add delta → atomic write. History is append-only JSONL
  (`O_APPEND`, single `write` per line) capped at 10 000 lines (compacted under lock).
- **Rationale**: Two concurrent sessions never lose counts or corrupt files (spec edge case), no
  DB dependency, human-inspectable files.
- **Alternatives**: `bbolt` (rejected: exclusive file lock blocks a second session);
  `modernc.org/sqlite` (rejected: +10 MB binary, overkill for counters).

## R9. Configuration

- **Decision**: `config.yaml` parsed with `go.yaml.in/yaml/v3`; typed struct with a key registry
  (`recommender.model`, `registry.url`, `cache.ttl`, `probe.timeout`, `suggestions.max`,
  `history.enabled`). Each key has parser + validator; unknown keys rejected by `config set`.
  `recommender.model` validated against the strategy registry (only `default` in v1).
- **Rationale**: Human-editable, validated at the adapter boundary (Security section).
- **Alternatives**: `spf13/viper` (rejected: heavy, implicit precedence, hard to validate writes).

## R10. Recommender `default` model

- **Decision**: Hybrid scorer over **command templates** from the catalog
  (e.g. `docker logs {container}`) keyed by a **signature** (tool + subcommand path + signature
  positional such as kubectl resource, e.g. `kubectl get pods`).
  - Transition model: first-order Markov over signatures, conditioned on the previous command's
    exit class (`ok`/`err`): `P(next | prev, exit)`; counts = `α·prior + user` (user weight
    `β=3` per observation so personalization overtakes priors quickly), additive smoothing,
    backoff to unigram frequency when context unseen.
  - Lexical: BM25 over template tokens + description against the typed prefix (only for
    completion; prefix match on the current token is a hard filter, BM25 ranks within).
  - Failure bonus: deterministic boost when a failing entity exists of the kind a template's slot
    expects and the template is tagged `diagnostic` in the catalog (`logs`, `describe`,
    `inspect`), ensuring SC-004.
  - Error extractors: plugin regex on captured output → `Signal` (e.g. `no such container`) that
    boosts templates listed in the rule.
  - Slot filling: entities of the slot kind, ordered failing-first then most-recent; namespace
    taken from `-n` in the typed line or the active context.
  - Final score: `w_t·log P + w_l·BM25 + w_f·failure + w_s·signal`, weights in plugin-independent
    defaults (overridable later per model).
- **Rationale**: Pure Go, explainable (`reason` per suggestion), meets Principle I, fast (<1 ms
  for catalogs of a few hundred templates).
- **Alternatives**: n-gram > 1 (deferred to v2 benchmark cycle), GBDT ranker (v2).

## R11. Secret sanitization

- **Decision**: Ordered RE2 rules applied to the command line before it is recorded or logged:
  flag values for `--password|--token|--secret|--api-key|--auth|-p <val>` patterns
  (`docker login -p`), `KEY=VALUE` env assignments where KEY matches
  `(?i)(pass|token|secret|key|auth|credential)`, URL userinfo `scheme://user:pass@`,
  `Authorization: Bearer …`, well-known token shapes (GitHub `gh[pousr]_…`, AWS `AKIA…`,
  JWT `eyJ…\.…\.…`, Slack `xox[abpr]-…`), long high-entropy hex/base64 (≥32 chars).
  Replacement `<redacted>`. Only signatures and sanitized lines are stored.
- **Rationale**: Principle IV, SC-008 tested with a reference corpus.
- **Alternatives**: store only signatures (rejected: loses entity-name recency used for ranking).

## R12. Entity manager

- **Decision**: `internal/entities.Manager` holds a cache keyed by `(plugin, kind, scope)` with
  TTL (`cache.ttl`, default 5 s) and a single-flight refresh per key (`golang.org/x/sync/singleflight`).
  `Get` never blocks: returns cached entities + `stale` flag and triggers async refresh if expired.
  Refresh runs probes with `context.WithTimeout(probe.timeout, default 1.5 s)`; errors are
  classified (`binary_missing`, `unreachable`, `timeout`, `parse_error`) and surfaced as a
  non-blocking notice. Refresh is also triggered after each executed plugin command. Max 500
  entities per kind kept.
- **Rationale**: Constitution V, FR-017/018.
- **Alternatives**: periodic polling (rejected: wasteful; refresh-on-demand suffices).

## R13. Observability (local)

- **Decision**: `log/slog` JSON handler writing to `~/.local/state/mcli/mcli.log` with a small
  size-based rotation (5 MiB × 3) implemented in-house; level `info`, `--debug`/`MCLI_DEBUG=1`
  → `debug`. `internal/telemetry` (local only) provides counters and latency histograms
  (fixed buckets) labeled `component/operation/provider/status`; snapshot merged into
  `metrics.json` at session exit and on admin command completion; `mcli doctor` prints them plus
  health checks (config valid, plugins valid, target binaries on PATH, probe dry-run with timeout).
- **Rationale**: Constitution VIII without transmitting anything.
- **Alternatives**: Prometheus client (rejected: no network service; adds deps).

## R14. Offline training pipeline

- **Decision**: `training/` Python 3.12 project managed by `uv` (`pyproject.toml`, `uv.lock`),
  linted with `ruff`, tested with `pytest`. Sources:
  1. `training/data/workflows/*.txt` — curated, license-clean command sequences transcribed from
     public official docs/tutorials (Docker and Kubernetes docs, CC BY 4.0), one session per block.
  2. Optional `fetch_tldr.py` — downloads a pinned tldr-pages release (CC BY 4.0) to derive
     unigram command frequencies.
  Pipeline: `normalize.py` (tokenize, map to signatures using the same catalog JSON as the Go
  plugin) → `priors.py` (count transitions with exit-class `ok`, unigram freqs, deterministic
  ordering) → `export.py` writes `registry-seed/plugins/<name>/priors.json` with
  `schema_version`, source hashes, and generation metadata. Deterministic (no randomness).
- **Rationale**: Constitution II (training separate, portable JSON artifacts), reproducible.
- **Alternatives**: mining public shell histories from GitHub (rejected for v1: licensing and
  secret-leak risks); NL2Bash (GPL-3.0, mostly non-docker).

## R15. Packaging & CI

- **Decision**: GoReleaser v2 (`.goreleaser.yaml`) building `darwin/{arm64,amd64}`,
  `linux/{amd64,arm64}`, archives + `checksums.txt`, `brews:` section publishing to tap
  `italo-batista/homebrew-tap` (token from CI secret `HOMEBREW_TAP_GITHUB_TOKEN`), plus a
  template formula in `packaging/homebrew/mcli.rb.tmpl` for manual taps. Version injected via
  `-ldflags -X main.version`. GitHub Actions: `ci.yml` (gofmt, golangci-lint, `go vet`,
  `go test -race ./...`, `govulncheck`, cross-build, `goreleaser check`, registry-seed validation,
  `ruff`+`pytest` for training), `release.yml` (tag → GoReleaser), `registry.yml` (build and
  upload `index.json` + packages to the `registry` release).
- **Rationale**: Constitution II/VII.
- **Alternatives**: hand-written Makefile releases (rejected: error-prone checksums/tap).

## R16. Testing strategy

- **Decision**: Unit tests per package (table-driven); fake `core.Runner` returning fixture
  outputs (`testdata/docker_ps.jsonl`, `testdata/kubectl_pods_crashloop.json`); `httptest.Server`
  registry with tampered/incompatible packages; `t.TempDir()` + `MCLI_HOME` for stores; bubbletea
  model tests driving key messages; an integration test compiling a fake `docker`/`kubectl`
  (`internal/testutil/fakecli`, selected via `PATH`) to exercise real exec + PTY; `go test -race`.
  Offline evaluation harness `internal/recommender/eval_test.go` computing Hit@3 on held-out
  workflow sequences (SC-005).
- **Rationale**: Constitution X; no real daemon/cluster/network in CI.
