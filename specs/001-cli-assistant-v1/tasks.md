---

description: "Task list for mcli v1 — Interactive CLI Assistant"
---

# Tasks: mcli v1 — Interactive CLI Assistant

**Input**: Design documents from `/specs/001-cli-assistant-v1/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md

**Tests**: REQUIRED — Constitution X mandates unit + integration tests for every change, and the
implementation request asks for tests of entity parsers, registry (mock HTTP + checksum), the
`default` model, and persistent configuration. Within each phase, test tasks come before the code
they cover.

**Organization**: Tasks are grouped by user story. The user's requested increments map as:
(1) core/config/sanitized storage → Phase 2; (2) registry + seeds + priors → Phase 3 (US1);
(3) entity engine → Phase 4a; (4) `default` model → Phase 4b + Phase 6; (5) interactive session →
Phase 4c + Phase 5; (6) subcommands + integration + GoReleaser/Homebrew → Phases 3, 7, 8, 9.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: US1–US6 from spec.md

## Path Conventions

Single Go module at repo root (`cmd/`, `internal/`, `tools/`), plus `registry-seed/`, `training/`,
`packaging/` — see plan.md §Project Structure.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization and tooling

- [X] T001 Initialize Go module `github.com/italo-batista/mcli` with `go 1.27` + `toolchain` directive in go.mod and create directories from plan.md §Project Structure (cmd/mcli, internal/*, tools/registry-build, registry-seed, training, packaging/homebrew, docs/architecture)
- [X] T002 [P] Add `.golangci.yml` (gofmt, goimports, govet, staticcheck, errcheck, revive exported-comment rule) and `Makefile` targets `build`, `test`, `lint`, `fmt`, `registry`, `cover` in repo root
- [X] T003 [P] Create `VERSION` (0.1.0), `CHANGELOG.md` (Keep a Changelog, Unreleased section) and update `.gitignore` (bin/, dist/, registry-seed/dist/, training/.venv/, coverage files)
- [X] T004 [P] Create `cmd/mcli/main.go` with ldflags-injected `version`, `commit`, `date` variables calling `cli.Execute()` from `internal/cli/root.go` (stub root command)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core contracts, local storage, configuration, sanitization, telemetry, plugin model —
required by every story (user increment 1).

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### Core contracts

- [X] T005 Define domain types in `internal/core/types.go`: EntityKind, Entity (data-model.md Entity.Kind, Entity.Scope, Entity.Failing, Entity.SeenAt), ParsedCommand, ExecutedCommand (data-model.md ExecutedCommand.ExitClass, ExecutedCommand.OutputTail — in memory only), Signal, Suggestion (data-model.md Suggestion.Kind, Suggestion.Replace), CompletionRequest (data-model.md CompletionRequest.Expect), CommandEvent, EntitySnapshot, MetricsQuery/MetricSeries — with doc comments
- [X] T006 Define interfaces CLIPlugin, EntityProbe, Runner, RecommenderStrategy, MetricsProvider, SessionView exactly as contracts/go-interfaces.md in `internal/core/interfaces.go`
- [X] T007 [P] Implement user-facing error type (what/cause/next-step + exit code constants 0–5 from contracts/cli-commands.md) and ProbeError classes (`binary_missing`, `unreachable`, `timeout`, `parse_error`, `permission`) in `internal/core/errors.go`

### Paths & atomic storage

- [X] T008 [P] Write tests for XDG/MCLI_HOME resolution, 0700/0600 permissions, atomic write, and cross-process flock in `internal/paths/paths_test.go`
- [X] T009 Implement `internal/paths/paths.go` (Config/Data/State/Cache dirs per contracts/local-files.md) and `internal/paths/atomic.go` (WriteFileAtomic with temp+fsync+rename, Lock/Unlock via syscall.Flock)

### Configuration (persistent)

- [X] T010 [P] Write table-driven tests for config defaults, load/save round-trip, per-key validation and rejection keeping previous value, unknown-key rejection on set, preservation of unknown keys on load, corrupted YAML → actionable error naming the file, in `internal/config/config_test.go`
- [X] T011 Implement `internal/config/config.go` with key registry for data-model.md Config.recommender.model, Config.registry.url, Config.cache.ttl, Config.probe.timeout, Config.suggestions.max, Config.history.enabled (defaults/limits as defined there), YAML via go.yaml.in/yaml/v3, `schema_version: 1`, atomic save; model validator injected as a func to avoid importing recommender

### Sanitized history storage

- [X] T012 [P] Create reference secret corpus `internal/history/testdata/secrets.txt` (≥30 lines: flag passwords, `-p` docker login, env assignments, URL userinfo, bearer headers, GitHub/AWS/Slack/JWT tokens, high-entropy strings) plus expected sanitized outputs, and tests in `internal/history/sanitize_test.go` asserting no secret survives (SC-008) and benign commands are unchanged
- [X] T013 Implement RE2 sanitizer per research.md §R11 in `internal/history/sanitize.go`
- [X] T014 [P] Write tests for append-only JSONL store (concurrent appenders, 10 000-line cap compaction, clear) in `internal/history/store_test.go`
- [X] T015 Implement history store for data-model.md HistoryRecord.line (sanitized before write) in `internal/history/store.go`

### Telemetry (local only)

- [X] T016 [P] Implement slog JSON logger with size rotation (5 MiB × 3) and `--debug`/`MCLI_DEBUG` level in `internal/telemetry/log.go` with tests in `internal/telemetry/log_test.go`
- [X] T017 [P] Implement local counters + fixed-bucket latency histograms with bounded labels and merge-into `metrics.json` (data-model.md Local Metrics) in `internal/telemetry/metrics.go` with tests in `internal/telemetry/metrics_test.go`

### Declarative plugin model

- [X] T018 [P] Write tests for the minimal path language (`a.b`, `a[].b`, `a[0].b`, depth limit 12, invalid segments) in `internal/plugin/jsonpath/jsonpath_test.go`
- [X] T019 Implement path parser/evaluator over `any` JSON values in `internal/plugin/jsonpath/jsonpath.go`
- [X] T020 Implement package types + strict decoding + `Validate()` in `internal/plugin/package.go` enforcing data-model.md PluginPackage.plugin_api_version, PluginPackage.name, PluginPackage.version, PluginPackage.description, PluginPackage.binary, probe argv[0]==binary, RE2 patterns ≤512 chars, template slots ∈ declared kinds (contracts/plugin-package.md constraints)
- [X] T021 [P] Write validation tests with valid and invalid fixtures (unknown field, bad name, argv[0] mismatch, bad regex, undeclared slot, wrong api version) in `internal/plugin/package_test.go` and `internal/plugin/testdata/`
- [X] T022 [P] Write tests for line tokenizer (quotes, escapes, shell-operator detection), catalog walk, signature computation (incl. kubectl `get pods` signature_arg), and completion context (`Expect` = subcommand/flag/flag_value/arg, prefix, `-n` namespace extraction) in `internal/plugin/catalog/catalog_test.go`
- [X] T023 Implement tokenizer and catalog walker (data-model.md Catalog Command.signature_arg, Flag.takes_value, Flag.value_kind, Arg.kind, Template.tags) in `internal/plugin/catalog/catalog.go`
- [X] T024 [P] Write probe-parsing tests from fixtures `internal/plugin/testdata/docker_ps.jsonl`, `docker_images.jsonl`, `kubectl_pods_crashloop.json`, `kubectl_namespaces.json`, `kubectl_config_view.json` asserting entity names, scopes, states and Failing flags (CrashLoopBackOff, ImagePullBackOff, Error, OOMKilled, Failed; docker `Exited (1)`, dead, restarting; `Exited (0)` not failing) in `internal/plugin/probe_test.go`
- [X] T025 Implement declarative EntityProbe (formats json/jsonl/lines, `{scope}` whole-element substitution with namespace validation, failure rules equals/in/matches) using core.Runner in `internal/plugin/probe.go`
- [X] T026 Implement declarative CLIPlugin (Classify, ExtractSignals via error_extractors on OutputTail, Metrics() returns nil,false) and `Load(bytes) (core.CLIPlugin, error)` in `internal/plugin/plugin.go` with tests in `internal/plugin/plugin_test.go`

### Execution port

- [X] T027 [P] Implement os/exec Runner (argv only, ctx cancellation kills process group, stdout/stderr capture caps) in `internal/exec/runner.go` with tests in `internal/exec/runner_test.go`
- [X] T028 [P] Implement fake target CLI driven by `FAKECLI_SCENARIO` (scenarios: `healthy`, `crashloop`, `daemon_down`, `slow`, `interactive`) serving fixture outputs for probe argv and simple command outputs in `internal/testutil/fakecli/main.go` with fixtures under `internal/testutil/fakecli/scenarios/`
- [X] T029 [P] Implement `internal/testutil/testutil.go` helpers: temp MCLI_HOME, build fakecli into a temp PATH dir, fake core.Runner with scripted responses

**Checkpoint**: Foundation ready — `go test -race ./internal/...` green.

---

## Phase 3: User Story 1 — Set up the assistant for the tools I use (Priority: P1) 🎯 MVP

**Goal**: `mcli init` lists registry plugins, installs selected ones with SHA-256 + api-version
verification, atomically. Includes the seed plugins, offline priors pipeline, and registry build
tool (user increment 2).

**Independent Test**: quickstart.md Scenarios 1 and 3 — install docker only; tampered package refused
with exit 4 and no partial state.

### Tests for User Story 1

- [X] T030 [P] [US1] Write registry client tests with `httptest.Server`: index fetch, relative URL resolution, HTTPS enforcement (allow localhost/file), size cap, timeout, version selection by plugin_api_version major + highest semver, index cache write/read-stale in `internal/registry/client_test.go`
- [X] T031 [P] [US1] Write installer tests: checksum mismatch → exit-4 error and previous state intact; index/package name-version-api mismatch rejected; telemetry failure counter incremented; crash simulation between temp write and rename leaves old package; concurrent installs serialized by lock; `installed.json` round-trip in `internal/registry/install_test.go`

### Implementation for User Story 1

- [X] T032 [US1] Implement RegistryIndex types + strict decode/validate (data-model.md RegistryIndex) and HTTP/file fetcher with 10 s timeout, 5 MiB cap, cache to `cache/index.json`, recording telemetry counters/latency/failures (component=registry, operation=fetch_index|fetch_package) in `internal/registry/client.go`
- [X] T033 [US1] Implement verify + atomic install/remove + installed state (data-model.md InstalledPlugin.source, InstalledPlugin.active, InstalledPlugin.sha256), recording telemetry for install/verify outcomes (status=ok|checksum_mismatch|incompatible|io_error) in `internal/registry/install.go`
- [X] T034 [US1] Implement plugin loader that reads installed active packages from data dir and returns []core.CLIPlugin, reporting corrupted packages as actionable errors without crashing, in `internal/registry/loader.go` with tests in `internal/registry/loader_test.go`
- [X] T035 [P] [US1] Author docker seed plugin `registry-seed/plugins/docker/plugin.json` (catalog: ps, images, logs, exec, run, stop, start, restart, rm, rmi, inspect, stats, pull, build, compose subset, network/volume ls; templates with diagnostic tags; probes per contracts/plugin-package.md docker example; error extractors: "No such container", "Cannot connect to the Docker daemon")
- [X] T036 [P] [US1] Author kubectl seed plugin `registry-seed/plugins/kubectl/plugin.json` (catalog: get/describe/logs/exec/apply/delete/rollout/port-forward/config/top/scale/events with resource enums and -n/-o/-f/-A flags; templates; probes for pods, namespaces, deployments, context; failure rules; error extractors NotFound/Forbidden/connection refused)
- [X] T037 [P] [US1] Create training project `training/pyproject.toml` (Python 3.12, ruff, pytest; stdlib-only runtime), `training/README.md`, and curated workflow corpora `training/data/workflows/docker/*.txt` and `training/data/workflows/kubectl/*.txt` (sessions transcribed from public Docker/Kubernetes docs, with source URLs + license headers)
- [X] T038 [US1] Implement `training/mcli_training/normalize.py` (tokenize, map lines to signatures using registry-seed catalog JSON, mirroring Go signature rules), `priors.py` (deterministic transition + unigram counts, exit class `ok`), `export.py` (writes `registry-seed/plugins/<name>/priors.json` with schema_version and inputs_sha256), optional `fetch_tldr.py` (pinned tldr release) and CLI entry `python -m mcli_training build`
- [X] T039 [P] [US1] Write pytest tests for normalization/signature parity (shared fixture `training/tests/fixtures/signatures.json` also asserted by Go test in `internal/plugin/catalog/parity_test.go`) and deterministic output in `training/tests/test_pipeline.py`
- [X] T040 [US1] Generate and commit `registry-seed/plugins/docker/priors.json` and `registry-seed/plugins/kubectl/priors.json` by running the pipeline
- [X] T041 [US1] Implement `tools/registry-build/main.go` (merge priors into plugin.json, validate via internal/plugin, write `<name>-<version>.json` + `index.json` with sha256/size, optional `-base-url`) with test `tools/registry-build/main_test.go`; add `registry-seed/README.md` (publishing format/process) and `registry-seed/schema/plugin-package.schema.json` (informative)
- [X] T042 [US1] Implement `mcli add plugin <name>[@version]` (prints probe commands, warns if binary missing per FR-005b, maps errors to exit codes 3/4/5 with suggestions of similar names) in `internal/cli/plugin_add.go`
- [X] T043 [US1] Implement `mcli list plugins [--json]` (installed + available; offline shows cached index marked stale) in `internal/cli/plugin_list.go`
- [X] T044 [US1] Implement `mcli init [--plugins a,b] [--yes]` with interactive multi-select (pre-selects installed; deselected removed after confirmation; keeps learning data) in `internal/cli/init.go`
- [X] T045 [US1] Write CLI integration tests running cobra commands against `httptest` registry built from registry-seed via registry-build: init docker only, list shows kubectl available, tampered package exit 4, unknown plugin exit 5 in `internal/cli/plugin_integration_test.go`

**Checkpoint**: US1 independently functional (quickstart Scenarios 1, 3).

---

## Phase 4: User Story 2 — Run target commands and get the next step (Priority: P1)

**Goal**: Interactive session executes commands in a PTY, keeps entity cache fresh asynchronously,
and shows ranked next-command suggestions (user increments 3, 4, 5).

**Independent Test**: quickstart.md Scenario 2 — after `kubectl get pods` with a CrashLoopBackOff pod,
suggestion 1 targets that pod; Alt+1 fills, only Enter runs.

### 4a. Entity discovery engine

- [X] T046 [P] [US2] Write entity manager tests: Get never blocks (slow probe scenario), returns stale + triggers single refresh (singleflight), TTL expiry, timeout → ProbeError timeout, binary missing → disabled until found on PATH, error classification for daemon down, 500-entity cap, refresh-after-command, race detector in `internal/entities/manager_test.go`
- [X] T047 [US2] Implement `internal/entities/manager.go` (cache keyed by plugin/kind/scope, state machine per data-model.md Entity lifecycle, async refresh with `context.WithTimeout(probe.timeout)`, notices channel for UI, telemetry counters per probe)

### 4b. Recommender `default` — next-command ranking

- [X] T048 [P] [US2] Write strategy registry tests (Register/New/Names; unknown name error lists `default`) in `internal/recommender/registry_test.go`
- [X] T049 [US2] Implement strategy registry in `internal/recommender/registry.go`
- [X] T050 [P] [US2] Write `default` model Next tests: cold start from priors; failing pod → diagnostic template top-1 with real pod and namespace (SC-004); multiple failing entities ordered failing-first then recency; error signal boosts corrective template; only active plugins' templates; slot filling skips templates with unavailable entities; limit honored in `internal/recommender/defaultmodel/next_test.go`
- [X] T051 [US2] Implement transition scoring (smoothed `α·prior + β·user`, exit-class context, unigram backoff), failure and signal boosts, slot filling, reasons, telemetry (component=recommender, operation=next, latency) in `internal/recommender/defaultmodel/model.go` and `internal/recommender/defaultmodel/next.go`; register as `default`

### 4c. Session (execution + post-command suggestions)

- [X] T052 [P] [US2] Write routing tests (active plugin binary w/o shell operators → plugin argv path; operators or unknown tool → `$SHELL -c`; built-ins exit/quit/cd/clear/help) in `internal/shell/route_test.go`
- [X] T053 [US2] Implement router + built-ins (cd updates session WorkDir) in `internal/shell/route.go`
- [X] T054 [US2] Implement PTY exec command for bubbletea (`tea.ExecCommand`): creack/pty, raw stdin via cancelreader, SIGWINCH and Ctrl-\ forwarding, Ctrl-Z not suspending the session, output tee to stdout + 64 KiB ring buffer, exit code capture, child in its own session so Ctrl-C reaches it only, in `internal/exec/pty.go`
- [X] T055 [P] [US2] Write PTY integration tests using fakecli (`interactive` scenario reads stdin and echoes; streaming scenario killed by SIGINT; exit code propagation; tail capture bounded; no goroutine leak/keystroke theft after exit) in `internal/exec/pty_test.go`
- [X] T056 [US2] Implement session state (SessionView impl: WorkDir, Last, ActivePlugins, ActiveScope from context probes, Entities) in `internal/shell/session.go`
- [X] T057 [US2] Implement bubbletea model: prompt, line editor, Enter executes via router, post-command numbered suggestion panel (suggestions.max), Alt+1..5 fill, Ctrl-C clears line, Ctrl-D exits on empty, Ctrl-L, non-blocking notices cleared automatically after a successful refresh, non-zero exit code shown after output, history ↑/↓ in `internal/shell/model.go` and `internal/shell/view.go`
- [X] T058 [P] [US2] Write bubbletea model tests driving key messages: suggestion fill never executes; Enter executes exactly the line; Ctrl-C never exits; notices render; only active plugin suggestions in `internal/shell/model_test.go`
- [X] T059 [US2] Wire root command (no args) and `mcli shell` to start the session (TTY required else exit 2; no plugins → hint + passthrough-only), loading config, plugins, entities, recommender, telemetry, with global flags `--debug` and `--home`, in `internal/cli/root.go` and `internal/cli/shell.go`
- [X] T060 [US2] Write end-to-end session test with fakecli `crashloop` scenario and kubectl plugin: run `kubectl get pods`, assert top suggestion `kubectl logs <pod> -n shop` or describe within 300 ms (SC-003/SC-004) in `internal/shell/e2e_test.go`

**Checkpoint**: US1 + US2 = usable MVP.

---

## Phase 5: User Story 3 — Contextual autocomplete while typing (Priority: P2)

**Goal**: Ghost text + dropdown completions for subcommands, flags, enum values, entities; never blocks.

**Independent Test**: quickstart.md Scenario 5 and US3 acceptance scenarios.

- [X] T061 [P] [US3] Write BM25 index tests (tokenization of templates/descriptions, ranking, empty query) in `internal/recommender/defaultmodel/bm25_test.go`
- [X] T062 [US3] Implement BM25 index built at strategy init from active catalogs in `internal/recommender/defaultmodel/bm25.go`
- [X] T063 [P] [US3] Write Complete tests: `kubectl ge` → get; `kubectl logs w` → web-1, worker-2 from cache; `docker run --` → flags with descriptions; `-n` value → namespaces; daemon down → catalog completions + no block; p95 compute < 5 ms benchmark (`BenchmarkComplete`) in `internal/recommender/defaultmodel/complete_test.go`
- [X] T064 [US3] Implement Complete (prefix hard filter + BM25 + transition prior + entity recency; Replace ranges; telemetry operation=complete latency) in `internal/recommender/defaultmodel/complete.go`
- [X] T065 [US3] Implement ghost text (→/End/Tab accept), dropdown (Tab/Shift-Tab cycle, ↑/↓ navigate, Esc close), 30 ms debounce, in `internal/shell/completion.go` and integrate in `internal/shell/model.go`
- [X] T066 [P] [US3] Write model tests for ghost-text acceptance, dropdown navigation, ↑/↓ falling back to history when dropdown closed, and accept-only-fills invariant in `internal/shell/completion_test.go`

**Checkpoint**: US3 functional independently on top of foundation + session.

---

## Phase 6: User Story 4 — Suggestions adapt to my workflow (Priority: P2)

**Goal**: Local learning via Observe/Flush with sanitized persistence; history clear.

**Independent Test**: quickstart.md Scenario 7.

- [X] T067 [P] [US4] Write profile tests: Observe increments user counts; `docker stats` overtakes after 5 repetitions; Flush merges deltas from two concurrent sessions without loss (flock); recency cap 2 000; corrupted profile.json → reset with warning in `internal/recommender/defaultmodel/profile_test.go`
- [X] T068 [US4] Implement profile persistence (data-model.md UserProfile.transitions, UserProfile.unigrams, UserProfile.entity_recency; merge rule) with periodic 30 s and on-exit Flush in `internal/recommender/defaultmodel/profile.go`
- [X] T069 [US4] Hook session to call Observe + sanitized history append after each plugin command (skip passthrough; respect `history.enabled`) in `internal/shell/learn.go`
- [X] T070 [US4] Implement `mcli history clear [--yes]` (truncate history, reset user counts, keep priors) in `internal/cli/history.go` with test `internal/cli/history_test.go`
- [X] T071 [P] [US4] Implement offline evaluation harness computing Hit@1/Hit@3/MRR on held-out workflow sequences from `training/data/workflows` (cold start ≥ 50% Hit@3; personalized improves) in `internal/recommender/defaultmodel/eval_test.go`

**Checkpoint**: personalization verified.

---

## Phase 7: User Story 5 — Manage plugins over time (Priority: P2)

**Goal**: update/remove/add --file; immediate effect in running sessions.

**Independent Test**: quickstart.md Scenarios 2 and 4.

- [X] T072 [P] [US5] Write tests for update (per-plugin atomic, continue on error, non-zero exit if any failed), remove, `--file --sha256`, offline errors mentioning `--file` in `internal/cli/plugin_manage_test.go`
- [X] T073 [US5] Implement `mcli update plugins [name…]` in `internal/cli/plugin_update.go`
- [X] T074 [US5] Implement `mcli remove plugin <name>` in `internal/cli/plugin_remove.go`
- [X] T075 [US5] Implement `add plugin --file <path> --sha256 <hex>` path in `internal/cli/plugin_add.go` reusing installer verification
- [X] T076 [US5] Implement installed-state change detection in running session (stat `installed.json` mtime at each prompt → reload plugins, rebuild BM25) in `internal/shell/reload.go` with test `internal/shell/reload_test.go`

---

## Phase 8: User Story 6 — Persistent configuration (Priority: P3)

**Goal**: `config get|set|list` with validation.

**Independent Test**: quickstart.md Scenario 8.

- [X] T077 [US6] Implement `mcli config get [key]`, `config set <key> <value>` (exit 2 on invalid, lists models for recommender.model), `config list` in `internal/cli/config.go`
- [X] T078 [P] [US6] Write CLI tests: persistence across fresh process (new cobra root), invalid TTL/URL rejected and unchanged, unknown model lists `default` in `internal/cli/config_test.go`

---

## Phase 9: Polish & Cross-Cutting Concerns

- [X] T079 [P] Implement `mcli doctor [--json]` (config valid, plugins verified, binaries on PATH, probe dry-run with timeout, local metrics snapshot) in `internal/cli/doctor.go` with test `internal/cli/doctor_test.go`
- [X] T080 [P] Implement `mcli version` (version, commit, date, plugin API version) in `internal/cli/version.go`
- [X] T081 [P] Add `.goreleaser.yaml` (CGO_ENABLED=0; darwin/linux × amd64/arm64; archives; checksums; `brews` to `italo-batista/homebrew-tap` with `HOMEBREW_TAP_GITHUB_TOKEN`) and `packaging/homebrew/mcli.rb.tmpl`
- [X] T082 [P] Add GitHub Actions `.github/workflows/ci.yml` (gofmt check, golangci-lint, go vet, `go test -race ./...`, govulncheck, cross-build matrix, `goreleaser check`, registry-build validation, ruff + pytest in training/), `.github/workflows/release.yml` (tag → GoReleaser), `.github/workflows/registry.yml` (build + upload registry-seed/dist to `registry` release)
- [X] T083 [P] Add `.github/pull_request_template.md` with sections required by Constitution XI (what, why, architectural impact, tests, bug-hunt findings)
- [X] T084 [P] Write `README.md` (install via brew, build from source, quickstart, commands, key bindings, privacy statement, troubleshooting) and `docs/architecture/v0.1.0.md` (components, data flows, Mermaid diagrams, local observability)
- [X] T085a [P] Document external release dependencies (create GitHub release `registry`, create `italo-batista/homebrew-tap`, set `HOMEBREW_TAP_GITHUB_TOKEN`) and the `file://` registry fallback in `docs/releasing.md`
- [X] T085 Update `CHANGELOG.md` for 0.1.0 and verify `VERSION`
- [X] T086 Run quickstart.md scenarios 1–9 manually/automatically with fakecli and fix discrepancies
- [X] T087 Bug-hunting pass (Constitution X): edge inputs (empty line, unicode, very long lines, unmatched quotes), `go test -race -count=3`, timeouts/cancellation, dependency failure modes, terminal restoration; record findings in `specs/001-cli-assistant-v1/bug-hunt.md` and add regression tests
- [X] T088 Run `gofmt -l`, `go vet`, `golangci-lint run` (if available), `go test -race -cover ./...`; ensure zero findings

---

## Dependencies & Execution Order

### Phase Dependencies

- Setup (P1) → Foundational (P2) → US1 (P3) → US2 (P4) → {US3, US4, US5, US6} → Polish
- US2 needs installed plugins (US1 loader) for real use but its tests rely on fixtures only.
- US3 and US4 extend the `default` model and session from US2.
- US5 extends US1 commands; US6 depends only on Foundational config (can run right after Phase 2).

### Within Each Story

Tests first (must fail), then types/services, then CLI/session wiring, then integration test.

### Parallel Opportunities

- Phase 1: T002, T003, T004.
- Phase 2: T008, T010, T012, T014, T016, T017, T018, T021, T022, T024, T027, T028, T029 in parallel
  (different packages).
- US1: T030/T031 tests; T035/T036/T037 content authoring in parallel.
- US2: entity engine (T046–T047) ∥ recommender (T048–T051) ∥ routing/PTY (T052–T055).
- After US2: US3, US4, US5, US6 can be split across developers.

## Parallel Example: User Story 1

```text
Task: "T030 registry client tests in internal/registry/client_test.go"
Task: "T031 installer tests in internal/registry/install_test.go"
Task: "T035 docker seed plugin in registry-seed/plugins/docker/plugin.json"
Task: "T036 kubectl seed plugin in registry-seed/plugins/kubectl/plugin.json"
Task: "T037 training project + corpora in training/"
```

## Implementation Strategy

### MVP First

1. Phases 1–2 → foundation.
2. Phase 3 (US1) → plugins installable and verified.
3. Phase 4 (US2) → session with next-command suggestions. **STOP and validate** (quickstart 1–3).

### Incremental Delivery

US3 (autocomplete) → US4 (personalization) → US5 (plugin lifecycle) → US6 (config UX) → Polish
(release pipeline, docs, bug hunt). Each increment keeps `go test -race ./...` green and is
committed separately.

---

## Backlog (post-v0.1.0, tracked in GitHub issues)

Not part of the v1 scope. Each task links its issue. Larger items (v2/v3, aliases, new plugins) get
their own SDD cycle (`/speckit.specify` → … → `/speckit.implement`) in a new `specs/NNN-*/`
directory. When a cycle starts, it replaces the task here with a link to its spec.

### v1 follow-ups

- [ ] T089 Review the 54 pending requirement-quality checklist items in `specs/001-cli-assistant-v1/checklists/` (#6)
- [ ] T090 Make the Homebrew cask install on Linux (macOS-only `xattr` step, formula, or notarization) in `.goreleaser.yaml` (#7)
- [ ] T091 Do not lose Ctrl-C or keystrokes between Enter and child start in `internal/exec/pty.go` + e2e regression in `cmd/mcli/session_e2e_test.go` (#8)
- [ ] T092 Accept `config set` values that start with `-` without `--` in `internal/cli/config.go` (#9)

### New features

- [ ] T093 User-defined command aliases/abbreviations (`mcli alias set|list|remove`, e.g. `k`/`kube` → `kubectl`): config in `internal/config/`, expansion before routing in `internal/shell/route.go`, alias-aware completion/suggestions, canonical learning (#14)
- [ ] T094 [P] Plugin `git` in `registry-seed/plugins/git/` (catalog, branch/tag/remote/file probes, conflict signals, priors) (#10)
- [ ] T095 [P] Plugin `gh` (GitHub CLI) in `registry-seed/plugins/gh/` (PR/issue/run probes, failing-check signals, priors) (#11)
- [ ] T096 [P] Plugin `kind` in `registry-seed/plugins/kind/` (cluster/node probes, cross-plugin priors with docker/kubectl) (#12)
- [ ] T097 Plugin `kafka` in `registry-seed/plugins/kafka*/`: decide the target CLI(s) first (Apache scripts / kcat / kafkactl), then the catalog, probes and priors (#13)

### v2 — `002-multi-model-benchmark`

- [ ] T098 Reproducible benchmark suite (Hit@1/3/5, MRR, p95 latency, memory) extending `internal/recommender/defaultmodel/eval_test.go` (#4)
- [ ] T099 Additional local models behind `RecommenderStrategy` (bm25, gbdt from `training/`, ngram), selectable via `config set recommender.model` (#3)

### v3 — `003-shell-resource-charts`

- [ ] T100 Resource charts in the session through `MetricsProvider` (pod counts by status/namespace, CPU/memory) (#5)

### Repository hygiene (non-critical)

- [ ] T101 [P] `CONTRIBUTING.md` (setup, make targets, SDD flow, PR rules, plugin authoring, branch protection) (#16)
- [ ] T102 [P] Plugin format and public interfaces in `docs/api/` (JSON Schema for plugin/priors/index, validated in CI) (#17)
- [ ] T103 [P] `.github/CODEOWNERS` (#18)
- [ ] T104 [P] AI agent context files (`CLAUDE.md` / `AGENTS.md`) (#19)
- [ ] T105 [P] ADRs for the key decisions in `docs/adr/` (#20)
- [ ] T106 Pre-commit hooks (lefthook/pre-commit: gofmt, vet, golangci-lint, ruff, gitleaks) (#21)
- [ ] T107 [P] `.editorconfig` (#22)
- [ ] T108 Configure and document branch protection for `main` (#23)
- [ ] T109 [P] CodeQL scanning in `.github/workflows/` (#24)
- [ ] T110 [P] Secrets detection with gitleaks in CI (allowlist for the sanitizer fixtures) (#25)
- [ ] T111 [P] `SECURITY.md` and private vulnerability reporting (#26)
- [ ] T112 [P] `.github/dependabot.yml` for gomod, github-actions and pip (#27)
