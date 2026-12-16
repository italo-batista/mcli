# mcli Constitution

mcli ("Magical CLI" / "My CLI") is a locally installed Go binary that offers an interactive
session with contextual autocomplete and next-command suggestions for other CLIs (e.g. `docker`,
`kubectl`), without any LLM.

## Core Principles

### I. Zero LLM & 100% Local, Free Execution (NON-NEGOTIABLE)

- The product MUST NOT depend on LLM APIs, paid external keys, or generative inference at
  runtime. No production code path may call a hosted model.
- Every recommendation and autocomplete MUST be computed locally inside the Go binary using
  Information Retrieval (e.g. BM25/TF-IDF), lightweight statistical/predictive models (e.g.
  Markov/n-gram transitions), deterministic rules, and structured parsing of the local CLIs'
  output.
- The only network access permitted at runtime is fetching declarative plugin packages from the
  configured plugin registry (Principle IV), and it MUST be triggered by an explicit user command
  (`init`, `add plugin`, `update plugins`, `list plugins`).

**Rationale**: Cost, privacy, and predictability — the tool must work offline, for free, and
produce explainable suggestions.

### II. Single Go Binary & Homebrew Distribution

- The production CLI MUST compile to a single static Go binary (`CGO_ENABLED=0`) that requires no
  Python, Node, or other runtime on the user's machine.
- Releases MUST be published as GitHub Releases for at least `darwin/arm64`, `darwin/amd64`,
  `linux/amd64`, `linux/arm64`, with SHA-256 checksums, and installable through a Homebrew Tap.
- Offline data mining, training, and benchmarking scripts MAY use other languages (e.g. Python)
  but MUST live in a separate directory (`training/`), be reproducible, and emit portable,
  versioned artifacts (e.g. schema-versioned JSON) consumed natively by the binary.

**Rationale**: Simplicity of installation and operation; one artifact to build, sign, and ship.

### III. Interface-Oriented Modular Architecture

- The core MUST NOT contain hardcoded logic for any specific target tool nor depend on a single
  recommendation algorithm. Tool knowledge lives in plugins; algorithms live behind strategies.
- Mandatory contracts (Go interfaces owned by the core domain package):
  - `CLIPlugin`: command catalog (subcommands, flags, descriptions), entity discovery probes,
    and context/error extractors.
  - `RecommenderStrategy`: the single entry point for ranking suggestions. v1 ships exactly one
    implementation, `default`; the rest of the CLI MUST interact only via the interface so that
    new models can be added and selected through persistent configuration in v2+.
  - `MetricsProvider`: optional plugin capability reserved for future in-terminal resource
    charts; it MUST exist as a contract even if unimplemented in v1.
- Every external integration (target CLIs, the plugin registry, the filesystem store, the
  terminal) MUST sit behind an adapter/port interface owned by the domain so implementations can
  be swapped, faked, or upgraded without changing domain code.
- Contracts that cross a distribution boundary (plugin manifest schema, registry index, training
  artifacts, config file) MUST be explicitly versioned (`plugin_api_version`, `schema_version`).
  Breaking changes MUST follow a versioning/deprecation path and MUST NOT ship silently.
- If a long-running network service is ever introduced, it MUST have a single bounded context,
  own its data, and communicate only via versioned contracts (OpenAPI, protobuf, JSON Schema).

**Rationale**: Modularity and Testability — new tools and new models are added as data or as new
implementations, never as edits scattered across the core.

### IV. Remote Registry Security & Local Privacy (NON-NEGOTIABLE)

- Plugins downloaded from the remote registry MUST be purely declarative (manifest, catalog,
  probe definitions, failure rules, pre-trained weights). Executing arbitrary remote code
  (scripts, binaries, templates evaluated as code) is prohibited.
- Probe definitions MAY only invoke the plugin's own declared target binary (e.g. `docker`,
  `kubectl`) with declared arguments, without a shell, and MUST be shown to the user on install.
- Every package MUST be verified by SHA-256 checksum against the registry index and by semver
  compatibility of `plugin_api_version` BEFORE activation. Failed verification MUST leave the
  previously installed state untouched (atomic install).
- Local command history used for personalization MUST never leave the user's machine and MUST
  be sanitized of common secret/token patterns (API keys, bearer tokens, passwords in flags or
  env assignments, URLs with credentials) before being persisted. Local files MUST be created
  with user-only permissions (`0600`/`0700`).

**Rationale**: Security and Trust — a registry is a supply-chain surface; history is sensitive.

### V. Responsiveness & Operational Safety

- Autocomplete in the interactive session MUST NOT block on calls to target CLIs. Entity lookups
  MUST be served from a local in-memory cache with a short TTL; refreshes MUST run asynchronously
  with strict timeouts and cancellation.
- When a target CLI or its backend (Docker daemon, Kubernetes cluster) is unreachable, the
  session MUST degrade gracefully (catalog-only suggestions, a non-blocking notice) and MUST
  NOT crash or hang.
- No suggestion may ever be executed automatically. Execution requires an explicit user action
  (e.g. accepting into the input line and pressing Enter).
- Interactive and long-running target commands (`exec -it`, `logs -f`, `port-forward`) MUST get
  a clean TTY passthrough and the terminal state MUST be restored afterwards.

**Rationale**: Performance and Human Factors — an assistant that lags or surprises the user is
worse than no assistant.

### VI. Reproducible Builds & Environment Parity

- Builds MUST be reproducible: pinned Go toolchain (`go.mod` `toolchain`), pinned dependencies
  (`go.sum`), pinned release tooling (GoReleaser config versioned in-repo), and deterministic
  training artifact generation (pinned Python dependencies, fixed seeds).
- The root README (or a linked setup doc) MUST contain current, copy-paste-executable steps to
  build, test, and run the CLI from a clean machine. A change that breaks these steps MUST update
  them in the same PR.
- Long-running network services, if any are introduced, MUST additionally ship as hardened
  container images (pinned base, multi-stage, non-root, no baked secrets) with Kubernetes
  manifests/Helm (probes, requests/limits) and a local orchestration path (Compose or
  kind/k3d) using the same images and configuration surface as production. The v1 plugin
  registry is a static index plus release assets and is not such a service.

**Rationale**: Resiliency and Human Factors — "works on my machine" is eliminated.

### VII. CI/CD & Release Readiness

- An automated CI pipeline MUST run on every PR and MUST block merge on failure of: format check,
  lint, unit tests, integration tests, race detector, cross-platform build, plugin manifest
  schema/checksum validation, and GoReleaser config check.
- The repository root MUST contain a `VERSION` file holding the current Semantic Version and a
  `CHANGELOG.md` (Keep a Changelog style). Both MUST be updated for every release; the release
  tag MUST match `VERSION`.
- Release artifacts MUST be versioned and checksummed; a floating reference (e.g. `latest`) alone
  is never a valid release reference. Container images, if any, MUST be tagged with version and
  commit SHA.

**Rationale**: Trust and Resiliency — every merge is verified and every release is traceable.

### VIII. Observability by Default (Local-First)

- The CLI MUST emit structured (JSON) logs to a local, rotated log file under the user's
  XDG state directory, including timestamp, level, component, operation, and a session ID.
  A `--debug` flag/env MUST increase verbosity. Logs MUST NOT contain secrets or raw unsanitized
  command lines.
- Every external integration (target CLI probe, registry HTTP call, store I/O) and the
  recommender MUST record at minimum a call counter, a latency measurement, and a failure counter
  labeled by component, operation, provider, and status, with bounded label values. These local
  metrics MUST be inspectable by the user (e.g. a `doctor`/`stats` subcommand) and MUST NOT be
  transmitted anywhere (Principle I/IV).
- Long-running network services, if any, MUST expose a Prometheus `/metrics` endpoint with the
  same counter/histogram/failure triad and have Grafana dashboards versioned as code.

**Rationale**: Observability — failures that cannot be seen cannot be fixed, without
compromising privacy.

### IX. Actionable Failure Handling & Alerting

- Every user-facing error MUST state what failed, the likely cause, and the next step (e.g.
  "Docker daemon unreachable — is Docker Desktop running? Suggestions use the catalog only.").
  Exit codes MUST be non-zero and documented for administrative subcommands.
- Release and registry publishing pipelines MUST fail loudly and notify maintainers through a
  zero-cost channel (e.g. GitHub notifications); credentials MUST come only from CI secrets.
- Long-running network services, if any, MUST have alert rules as code with configurable
  thresholds, evaluation windows, and anti-flapping (`for`, grouping, repeat intervals), routed
  to a zero-cost channel, each linking to an in-repo runbook.

**Rationale**: Resiliency and Human Factors — failures must tell the responder what to do.

### X. Automated Testing & Bug-Hunting Gate (NON-NEGOTIABLE)

- Every change MUST update affected tests and/or add new unit and integration tests. Untested
  behaviour changes MUST NOT be merged.
- Integration tests MUST exercise real wiring (command routing, config loading, plugin loading,
  serialization, error handling, and local metric emission) using test doubles behind adapter
  interfaces: fake target CLIs (fixture-driven executables or fake runners), `httptest` registry
  servers, and temp directories.
- Tests and CI MUST NEVER call LLMs, paid APIs, or real remote registries, and MUST NOT require
  a real Docker daemon or Kubernetes cluster.
- Before any implementation is declared done, a recorded bug-hunting pass MUST cover: edge and
  boundary inputs, concurrency (`go test -race`), timeouts and cancellation, dependency failure
  modes (daemon down, cluster unreachable, registry offline, checksum mismatch), terminal state
  restoration, and adjacent regressions. Bugs found MUST be fixed with a regression test or
  explicitly tracked.

**Rationale**: Testability and Trust — correctness is demonstrated, not assumed.

### XI. Code Standards, Documentation & PR Artifacts

- All code MUST pass the stack's standard formatter and linter with zero violations (Go:
  `gofmt`/`goimports` and `golangci-lint`; Python in `training/`: `ruff`), enforced in CI.
- All public interfaces, contracts, adapters, plugin/config schemas, and non-obvious logic MUST
  carry doc comments explaining purpose, inputs/outputs, errors, and invariants.
- Every release MUST add or update `docs/architecture/vX.Y.Z.md` describing components, data
  flows, external dependencies, and observability, using Mermaid diagrams where helpful.
- Every PR description MUST include: what changed, why, architectural impact, tests added/run,
  and bug-hunt findings (Principle X).

**Rationale**: Simplicity and Human Factors — consistent code and current documentation keep the
system understandable as it grows.

## System Quality Attributes

All designs, plans, and reviews MUST explicitly consider the system qualities defined at
https://design-principles.info. The principles above operationalize them as follows:

| Quality        | Primarily enforced by                                        |
|----------------|--------------------------------------------------------------|
| Simplicity     | II (single binary), III (plugins as data), XI (standards)    |
| Modularity     | III (CLIPlugin, RecommenderStrategy, MetricsProvider, ports) |
| Security       | IV (declarative plugins, checksums, sanitization)            |
| Trust          | IV (verification), VII (traceable releases), X (testing)     |
| Observability  | VIII (local logs and metrics)                                |
| Testability    | III (adapters), X (fakes, no real daemons in CI)             |
| Resiliency     | V (timeouts, degradation), IX (actionable errors)            |
| Performance    | V (non-blocking autocomplete, cache TTL)                     |
| Scalability    | III (new plugins/models without core changes)                |
| Human Factors  | V (no auto-exec, TTY passthrough), VI (bootstrap docs)       |

Every `plan.md` Constitution Check MUST state how the feature addresses each quality, or why a
quality is not applicable.

## Security & Secrets Requirements

- Secrets, credentials, and tokens MUST be provided via environment variables or a secret
  manager and MUST NEVER be committed, logged, persisted in history, or used as metric labels.
- The CLI MUST run with the invoking user's privileges only and MUST NOT require `sudo`.
- All inputs crossing an adapter boundary (registry index, plugin manifests, target CLI output,
  config files) MUST be validated; malformed input MUST be rejected with an actionable error,
  never cause a panic.
- Target CLIs MUST be executed via `exec` with argument vectors, never through a shell string
  built from untrusted data.
- Dependencies MUST be pinned and SHOULD be scanned for known vulnerabilities in CI
  (e.g. `govulncheck`).

## Development Workflow & Quality Gates

A change is mergeable only when ALL of the following hold:

1. CI is green: format, lint, unit, integration, race, cross-build, manifest validation (VII, X,
   XI).
2. No runtime code path calls an LLM or any network endpoint other than the plugin registry (I).
3. New/changed integrations record local metrics and structured logs (VIII).
4. Bootstrap docs still work, or are updated (VI).
5. Public interfaces, contracts, adapters, and schemas are documented (XI).
6. The bug-hunting pass is complete and its findings are in the PR summary (X).
7. For releases: `VERSION`, `CHANGELOG.md`, and `docs/architecture/vX.Y.Z.md` are updated and
   consistent (VII, XI).

## Governance

- **Supremacy**: This constitution supersedes conflicting practices, templates, and guidance.
  Specs, plans, and tasks produced via Spec Kit MUST pass a Constitution Check against it.
- **Applicability & Justified Deviations**: Principles use MUST/SHOULD per RFC 2119. Clauses
  scoped to "long-running network services" apply only when such a service exists. Any other
  deviation MUST be recorded in the feature plan's *Complexity Tracking* table with the principle
  affected, the reason, and the simpler/compliant alternative rejected. Undocumented deviations
  block merge. Principles I, IV, and X marked NON-NEGOTIABLE admit no deviation.
- **Amendments**: Changes to this document MUST be made via PR that includes a Sync Impact
  Report, updates to dependent templates/docs, and a migration note for in-flight work.
- **Versioning policy** (Semantic Versioning of this document):
  - MAJOR — removal or backward-incompatible redefinition of a principle or governance rule.
  - MINOR — new principle/section or materially expanded guidance.
  - PATCH — clarifications, wording, typo fixes with no semantic change.
- **Compliance review**: Every PR review MUST verify compliance with the Quality Gates above.
  Compliance SHOULD be re-audited at each release.

**Version**: 2.0.0 | **Ratified**: 2026-12-16 | **Last Amended**: 2026-12-16
