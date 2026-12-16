## What

<!-- What does this change do? Link the spec/task (e.g. specs/001-cli-assistant-v1, T0xx). -->

## Why

<!-- The problem or requirement (FR-/SC- ids) this addresses. -->

## Architectural impact

<!-- New/changed interfaces (CLIPlugin, RecommenderStrategy, MetricsProvider, Runner),
     packages, file formats, plugin API version, config keys. "None" is a valid answer. -->

## Tests

- [ ] Unit/integration tests added or updated (no network, no LLM, no paid API)
- [ ] `gofmt -l .` clean, `go vet ./...`, `golangci-lint run`
- [ ] `go test -race ./...` green

## Bug-hunt findings

<!-- Edge cases explored (empty/huge/unicode input, timeouts, cancellation, failing
     dependencies, terminal restoration) and what was found/fixed. -->

## Checklist

- [ ] No LLM / generative model / paid API at runtime (Constitution I)
- [ ] Errors say what happened, why and what to do next (Constitution IX)
- [ ] VERSION and CHANGELOG.md updated when user-visible
