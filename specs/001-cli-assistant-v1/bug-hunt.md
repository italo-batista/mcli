# Bug Hunt — mcli v0.1.0 (T087)

**Date**: 2026-12-16
**Scope**: edge inputs, `go test -race -count=3`, quickstart run with the real binary under a PTY (T086).

| # | Finding | Severity | Status | Regression test |
|---|---------|----------|--------|-----------------|
| B1 | On macOS, keystrokes typed during a child command were sometimes "stolen" by the REPL reader. Cause: `cancelreader` uses kqueue, which does not work on ttys. | High | Fixed: input is read through `/dev/tty`, which uses the select implementation (PTY exec + `tea.WithInputTTY`) | `cmd/mcli/session_e2e_test.go` |
| B2 | A failing probe (cluster unreachable) ran again on every keystroke. | Medium | Fixed: per-key backoff of 1 TTL (`triedAt`) | `internal/entities/manager_test.go` (`TestUnreachableThenRecovered`) |
| B3 | Failing entities from another plugin (crashloop pods) outranked the user's personalized commands right after a `docker` command. | Medium | Fixed: `otherPluginMult` 0.25 on the failing boost | `TestFailingEntitiesOfOtherPluginDoNotDominate` |
| B4 | `mcli config set cache.ttl -1s` was interpreted as a flag by cobra, with an obscure message. | Low | Mitigated: printError adds the hint "values that start with '-' must follow `--`" (exit 2) | `internal/cli/config_test.go` |
| B5 | Persisted history escaped `<redacted>` as `<…`, so it was unreadable. | Low | Fixed: `SetEscapeHTML(false)` | `internal/history` tests + e2e S9 |
| B6 | `doctor` reported parse warnings for deployments/contexts in the fake CLI. | Low (test-only) | Fixed in `fakecli` | `internal/cli/doctor_test.go` |
| B7 | Edge inputs (empty, whitespace, unicode/emoji, unclosed quotes, trailing `\`, 10k-character lines, out-of-range cursor) | — | No panic/blocking found | `internal/shell/edge_test.go` |
| B8 | Ctrl-C pressed between Enter and the child process starting (or typeahead while a command finishes) can be lost. | Low | Known limitation (window < 50ms) | — |
| B9 | The SIGWINCH-forwarding goroutine in `PTYCommand` survives the end of the command (the `winch` channel is never closed after `signal.Stop`). | Low | Fixed: closes `winch` after `signal.Stop` | `internal/exec/pty_test.go` (race) |
| B11 | The test helper `drain` ran `waitNotice` synchronously and hung `TestE2ECrashLoopSuggestion` once the fakecli stopped emitting a parse warning. | Medium (test-only) | Fixed: `drain` uses `runBounded` (3s) | `internal/shell/model_test.go` |
| B10 | Apparent "hangs" in long tests during local runs. Cause: the machine sleeping (monotonic timers pause). Not a product bug. | — | Documented | — |

## Notes

- Tests never use the real registry, LLMs, or paid APIs. Remote registries are `httptest`/`file://`, and the CLIs are `fakecli`.
- Recommendation is deterministic: priors are regenerated with no diff (`training/`).
