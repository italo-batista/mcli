<!--
SYNC IMPACT REPORT
==================
Version change: (unratified template) → 1.0.0
Bump rationale: Initial ratification. The previous file was the unfilled
template with no project-specific principles to preserve, so the version
starts at 1.0.0 per the amendment policy.

Principles defined:
  - I.   Microservices & Modular Architecture            (new)
  - II.  Local-to-Cloud Parity, Containers & Kubernetes  (new)
  - III. CI/CD & Production Readiness                    (new)
  - IV.  Observability by Default                        (new)
  - V.   Actionable Failure Alerting                     (new)
  - VI.  Automated Testing & Bug-Hunting Gate            (new)
  - VII. Code Standards, Documentation & PR Artifacts    (new)

Sections added:
  - System Quality Attributes (from https://design-principles.info)
  - Security & Secrets Requirements
  - Development Workflow & Quality Gates
  - Governance

Sections removed: none

Templates requiring updates:
  ✅ .specify/templates/plan-template.md     — "Constitution Check" gates are
     derived from this file at plan time; no structural edit required.
  ✅ .specify/templates/spec-template.md     — no conflicting mandates.
  ✅ .specify/templates/tasks-template.md    — no conflicting mandates; tasks
     generated under this constitution MUST include test, observability,
     alerting, docs and bug-hunt tasks (enforced via Principles IV–VII).
  ✅ .specify/templates/checklist-template.md — no conflicting mandates.
  ⚠ .claude/skills/speckit-* — listed in .specify/integrations manifest but
     not present in this checkout; could not be reviewed.

Follow-up TODOs:
  - Create root VERSION (0.1.0 or 1.0.0) and CHANGELOG.md with the first release.
  - Create docs/architecture/ with the first release overview.
  - Reconcile sdd-steps.md (single static Go binary distributed via Homebrew)
    with Principles I–II (containerised microservices on Kubernetes); see
    Governance → "Applicability & Justified Deviations".
-->

# mcli Constitution

## Core Principles

### I. Microservices & Modular Architecture

- The system MUST be decomposed into services with clear **bounded contexts**;
  each service MUST own a single responsibility and its own data.
- Services MUST interact only through **explicit, versioned contracts**
  (e.g. OpenAPI, gRPC/protobuf, JSON Schema, or versioned event schemas).
  Reaching into another service's internals, database, or private packages is
  prohibited.
- Inter-service communication boundaries (sync vs. async, timeouts, retries,
  idempotency) MUST be documented per contract.
- Every external integration (third-party APIs, data stores, message brokers,
  CLIs, registries, notification channels) MUST sit behind an
  **adapter/port interface** owned by the domain. Domain logic MUST depend
  only on the interface, so implementations can be swapped, mocked, or
  upgraded without changing domain code.
- Breaking contract changes MUST follow a versioning/deprecation path; they
  MUST NOT be shipped silently.

**Rationale**: Modularity and Simplicity — small, decoupled units are easier
to reason about, test, scale, and replace independently.

### II. Local-to-Cloud Parity, Containers & Kubernetes

- Every service MUST ship as a reproducible, production-hardened container
  image: pinned base images, multi-stage builds, minimal runtime image,
  non-root user, no secrets baked in, deterministic dependency resolution.
- Every service MUST have Kubernetes manifests or a Helm chart defining at
  minimum: liveness, readiness (and startup where relevant) probes, CPU/memory
  requests and limits, and configuration injected via environment/ConfigMaps/
  Secrets.
- A local orchestration path (Docker Compose and/or a local Kubernetes such as
  kind/k3d/minikube) MUST run the full system with the same images and
  configuration surface used in production. Environment differences MUST be
  limited to configuration values.
- The root README (or a linked root-level setup doc) MUST contain current,
  copy-paste-executable steps to bootstrap the local environment from a clean
  machine. A change that breaks these steps MUST update them in the same PR.

**Rationale**: Resiliency and Human Factors — "works on my machine" is
eliminated; any developer can reproduce production behaviour locally.

### III. CI/CD & Production Readiness

- An automated CI pipeline MUST run on every PR and MUST block merge on
  failure of: format check, lint, unit tests, integration tests, and container
  image build.
- The pipeline MUST validate deployment artifacts (e.g. manifest/chart
  linting and rendering) so `main` is always deployable to production.
- The repository root MUST contain a `VERSION` file holding the current
  Semantic Version (MAJOR.MINOR.PATCH) and a `CHANGELOG.md`
  (Keep a Changelog style). Both MUST be updated for every release, and the
  release tag MUST match `VERSION`.
- Container images MUST be tagged with the release version (and commit SHA);
  `latest` alone is never a valid deployment reference.

**Rationale**: Trust and Resiliency — every merge is verified and every
release is traceable.

### IV. Observability by Default

- Every service MUST expose a Prometheus-compatible `/metrics` endpoint.
- Every API endpoint and every external integration MUST emit, at minimum:
  - a request/call **counter**,
  - a **latency histogram**,
  - a **failure counter**,
  labeled by `service`, `operation`, `dependency`/`provider` (where
  applicable), and `status`/`error_category`. Label values MUST be bounded
  (no user IDs, raw URLs, or other high-cardinality values).
- Every service MUST emit **structured logs** (JSON) including timestamp,
  level, service, operation, and a correlation/request ID propagated across
  service boundaries. Logs MUST NOT contain secrets or sensitive personal data.
- Grafana dashboards MUST be maintained **as code** and versioned in the
  repository, covering at least throughput, latency (percentiles), error
  rates, and service health for every service. New services or endpoints MUST
  update the dashboards in the same PR.

**Rationale**: Observability — failures that cannot be seen cannot be fixed.

### V. Actionable Failure Alerting

- Alert rules MUST be versioned as code (e.g. Prometheus/Alertmanager or
  Grafana alerting provisioning) alongside the dashboards.
- Rules MUST fire when failure counts, error rates, or availability/outage
  signals cross **configurable thresholds** over **defined evaluation
  windows**, and MUST use `for` durations, grouping, and/or repeat/cooldown
  intervals to suppress noise and flapping.
- Alerts MUST be routed to at least one **zero-cost channel** (e.g. SMTP email
  or a free webhook/messaging integration). Channel endpoints, credentials,
  and recipients MUST be supplied only via environment variables or secret
  stores — never hardcoded or committed.
- Every alert MUST link to a brief **runbook** (in-repo) stating meaning,
  likely causes, first diagnostic steps, and mitigation.

**Rationale**: Resiliency and Human Factors — alerts must be trustworthy,
quiet when healthy, and tell the responder what to do.

### VI. Automated Testing & Bug-Hunting Gate (NON-NEGOTIABLE)

- Every change MUST update affected tests and/or add new **unit and
  integration tests**. Untested behaviour changes MUST NOT be merged.
- Integration tests MUST exercise real application wiring — routing,
  configuration loading, serialization, error handling, and **metric
  emission** — using isolated test doubles (fakes/stubs/contract mocks) or
  ephemeral containers (e.g. Testcontainers, Compose-in-CI).
- CI MUST NEVER call paid external APIs or consume paid quotas; external
  providers MUST be replaced by test doubles behind their adapter interfaces
  (Principle I).
- Before any implementation is declared done, a dedicated **bug-hunting
  pass** MUST be performed and recorded, covering at least: edge cases and
  boundary inputs, concurrency/race conditions (run race detectors where the
  stack provides one), timeouts and cancellation, dependency failure modes,
  and regressions in adjacent behaviour. Bugs found MUST be fixed with a
  regression test or explicitly tracked.

**Rationale**: Testability and Trust — correctness is demonstrated, not
assumed.

### VII. Code Standards, Documentation & PR Artifacts

- **Formatting & linting**: All code MUST pass the stack's standard formatter
  and linter with zero violations (for Go: `gofmt`/`goimports` and
  `golangci-lint`; other stacks use their canonical equivalents), enforced in
  CI (Principle III).
- **Code documentation**: All public interfaces, service contracts, adapters,
  configuration schemas, and non-obvious logic MUST carry standard
  docstrings/doc comments explaining purpose, inputs/outputs, errors, and
  invariants.
- **Release architecture docs**: Every release MUST add or update an
  architecture overview at `docs/architecture/vX.Y.Z.md` describing services,
  data flows, external dependencies, and the observability/alerting topology,
  using Mermaid diagrams where helpful.
- **PR artifacts**: Every PR description MUST include a human-readable
  summary with: what changed, why, architectural impact, tests added/run, and
  bug-hunt findings (Principle VI).

**Rationale**: Simplicity and Human Factors — consistent code and current
documentation keep the system understandable as it grows.

## System Quality Attributes

All designs, plans, and reviews MUST explicitly consider the system qualities
defined at https://design-principles.info. The principles above operationalize
them as follows:

| Quality        | Primarily enforced by                                   |
|----------------|---------------------------------------------------------|
| Simplicity     | I (single responsibility), VII (standards, docs)        |
| Modularity     | I (bounded contexts, adapters, contracts)               |
| Security       | Security & Secrets Requirements, II (hardened images)   |
| Trust          | III (verified releases), VI (testing gate)              |
| Observability  | IV (metrics, logs, dashboards)                          |
| Testability    | VI (unit/integration, test doubles), I (adapters)       |
| Resiliency     | II (probes, limits), V (alerting), VI (failure modes)   |
| Scalability    | I (independent services), II (Kubernetes resources)     |
| Human Factors  | II (bootstrap docs), V (runbooks), VII (PR summaries)   |

Every `plan.md` Constitution Check MUST state how the feature addresses each
quality, or why a quality is not applicable.

## Security & Secrets Requirements

- Secrets, credentials, tokens, and alert-channel endpoints MUST be provided
  via environment variables or a secret manager and MUST NEVER be committed,
  logged, baked into images, or exposed via metrics labels.
- Containers MUST run as non-root with the least privileges required;
  Kubernetes workloads SHOULD set restrictive `securityContext` defaults.
- All inputs crossing a service or adapter boundary MUST be validated.
- Dependencies and base images MUST be pinned and SHOULD be scanned for known
  vulnerabilities in CI.

## Development Workflow & Quality Gates

A change is mergeable only when ALL of the following hold:

1. CI is green: format, lint, unit tests, integration tests, image build,
   deployment-artifact validation (III, VI, VII).
2. New/changed endpoints and integrations emit the required metrics and logs,
   and dashboards/alerts/runbooks are updated where affected (IV, V).
3. Local bootstrap docs still work, or are updated (II).
4. Public interfaces, contracts, adapters, and config schemas are documented (VII).
5. The bug-hunting pass is complete and its findings are in the PR summary (VI).
6. For releases: `VERSION`, `CHANGELOG.md`, and `docs/architecture/vX.Y.Z.md`
   are updated and consistent (III, VII).

## Governance

- **Supremacy**: This constitution supersedes conflicting practices,
  templates, and guidance. Specs, plans, and tasks produced via Spec Kit MUST
  pass a Constitution Check against it.
- **Applicability & Justified Deviations**: Principles use MUST/SHOULD per
  RFC 2119. Any deviation (e.g. a component that is intentionally not a
  containerised service, such as a locally distributed client binary) MUST be
  recorded in the feature plan's *Complexity Tracking* table with the
  principle affected, the reason, and the simpler/compliant alternative
  rejected. Undocumented deviations block merge.
- **Amendments**: Changes to this document MUST be made via PR that includes
  a Sync Impact Report, updates to dependent templates/docs, and a migration
  note for in-flight work.
- **Versioning policy** (Semantic Versioning of this document):
  - MAJOR — removal or backward-incompatible redefinition of a principle or
    governance rule.
  - MINOR — new principle/section or materially expanded guidance.
  - PATCH — clarifications, wording, typo fixes with no semantic change.
- **Compliance review**: Every PR review MUST verify compliance with the
  Quality Gates above. Compliance SHOULD be re-audited at each release.

**Version**: 1.0.0 | **Ratified**: 2026-12-16 | **Last Amended**: 2026-12-16
