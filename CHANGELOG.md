# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-16

### Added

- Interactive session (`mcli` / `mcli shell`):
  - commands run in a full pseudo-terminal, so `exec -it`, `logs -f` and `port-forward`
    work;
  - other commands pass through to `$SHELL -c`;
  - built-ins `cd`, `clear`, `help`, `exit`, `quit`.
- Next-command suggestions after every docker/kubectl command:
  - numbered panel, filled with `Alt+1..5`; only Enter executes;
  - diagnostic suggestions target the real failing container or pod, e.g.
    CrashLoopBackOff → `kubectl logs --previous <pod> -n <ns>`.
- Real-time autocomplete covering subcommands, flags with descriptions, enum values, and
  live entity names (containers, images, pods, deployments, namespaces, contexts):
  - ghost text plus a dropdown;
  - BM25 search over template descriptions.
- `default` recommendation model:
  - cold-start priors from public workflows (offline pipeline in `training/`), blended
    with local personalization stored in `profile.json`;
  - selected via `recommender.model`; the strategy registry is ready for more models.
- Entity discovery:
  - read-only probes with a short TTL cache, strict timeout and background refresh;
  - non-blocking notices when the Docker daemon or the cluster is unreachable.
- Plugin management:
  - `init`, `add plugin [--file --sha256]`, `list plugins [--json]`, `update plugins`,
    `remove plugin`;
  - declarative packages verified with SHA-256 and semver, installed atomically;
  - running sessions reload changes live.
- Official plugin packages for `docker` and `kubectl` (`registry-seed/`).
- `config get/set/list` with validation. Keys: `recommender.model`, `registry.url`,
  `cache.ttl`, `probe.timeout`, `suggestions.max`, `history.enabled`.
- `history clear`, `doctor [--json]`, `version`.
- Local-only observability: rotating JSON log and a latency/counter metrics file.
- Secret redaction before history is persisted.
- Release pipeline: GoReleaser (darwin/linux × amd64/arm64) and a Homebrew tap; CI with
  race tests, lint, govulncheck and the training pipeline checks.

[Unreleased]: https://github.com/italo-batista/mcli/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/italo-batista/mcli/releases/tag/v0.1.0
