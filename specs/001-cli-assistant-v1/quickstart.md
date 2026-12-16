# Quickstart & Validation Guide: mcli v1

Runnable scenarios proving the feature end-to-end. Contracts: [cli-commands](contracts/cli-commands.md),
[plugin-package](contracts/plugin-package.md), [local-files](contracts/local-files.md).

## Prerequisites

- Go (version pinned in `go.mod`), `git`. Optional: `uv` (training), `goreleaser`, `golangci-lint`.
- Real `docker`/`kubectl` are **not** required: fake CLIs are provided for validation.

## Build & test

```bash
go build -o bin/mcli ./cmd/mcli
go test -race ./...
go run ./tools/registry-build -in registry-seed/plugins -out registry-seed/dist
```

Expected: all tests pass; `registry-seed/dist/` contains `docker-1.0.0.json`,
`kubectl-1.0.0.json`, `index.json` with SHA-256 per package.

## Isolated environment with local registry and fake CLIs

```bash
export MCLI_HOME=$(mktemp -d)
go build -o "$MCLI_HOME/fakebin/docker"  ./internal/testutil/fakecli
go build -o "$MCLI_HOME/fakebin/kubectl" ./internal/testutil/fakecli
export PATH="$MCLI_HOME/fakebin:$PATH"
export FAKECLI_SCENARIO=crashloop     # fixtures: running containers + one CrashLoopBackOff pod
./bin/mcli config set registry.url "file://$PWD/registry-seed/dist/index.json"
```

## Scenario 1 — Init with docker only (US1, AC: no kubectl suggestions)

```bash
./bin/mcli init --plugins docker --yes
./bin/mcli list plugins
```
Expect: docker `installed, active`; kubectl `available`. Start `./bin/mcli`, type `kub` → no
kubectl completion; run `docker ps` → suggestions only `docker …`.

## Scenario 2 — Add kubectl, failing pod prioritized (US5, US2, SC-004)

```bash
./bin/mcli add plugin kubectl
./bin/mcli           # then type: kubectl get pods  ⏎
```
Expect: suggestion 1 = `kubectl logs api-7f9c -n shop` (or `describe pod`) with reason
"CrashLoopBackOff"; `Alt+1` fills it; nothing runs until Enter.

## Scenario 3 — Tampered package refused (US1, SC-006)

```bash
cp -r registry-seed/dist /tmp/badreg && echo ' ' >> /tmp/badreg/kubectl-1.0.0.json
./bin/mcli remove plugin kubectl
./bin/mcli config set registry.url file:///tmp/badreg/index.json
./bin/mcli add plugin kubectl; echo "exit=$?"
```
Expect: checksum mismatch message, `exit=4`, `list plugins` shows kubectl not installed.

## Scenario 4 — Offline registry & missing binary (clarification 3)

```bash
./bin/mcli config set registry.url https://127.0.0.1:9/index.json
./bin/mcli add plugin kubectl; echo "exit=$?"    # exit=3, actionable message mentions --file
PATH=/usr/bin:/bin ./bin/mcli add plugin --file registry-seed/dist/kubectl-1.0.0.json \
  --sha256 "$(shasum -a 256 registry-seed/dist/kubectl-1.0.0.json | cut -d' ' -f1)"
```
Expect: second command installs with a warning that `kubectl` is not on PATH.

## Scenario 5 — Daemon down: typing stays responsive (US3, SC-002)

`FAKECLI_SCENARIO=daemon_down ./bin/mcli`, type `docker logs ` → flags/subcommands still
complete, notice "Docker daemon unreachable…", no freeze.

## Scenario 6 — Interactive/streaming commands (clarification 4, SC-009)

In the session: `docker exec -it api sh` (fake CLI echoes a prompt and reads stdin), type `exit`;
`docker logs -f api` then Ctrl-C. Expect: session survives, terminal echo/line editing restored,
suggestions shown afterwards.

## Scenario 7 — Personalization & sanitization (US4, SC-008)

Run `docker ps` → `docker stats` 5×; run `docker ps` again → `docker stats` is suggestion 1.
Run `docker login -p hunter2 reg.io`; `grep hunter2 "$MCLI_HOME"/data/history.jsonl` → no match.
`./bin/mcli history clear --yes` → rankings return to cold start.

## Scenario 8 — Config persistence (US6, SC-010)

```bash
./bin/mcli config set cache.ttl 10s && ./bin/mcli config get cache.ttl     # 10s
./bin/mcli config set recommender.model fancy; echo $?                      # 2, lists "default"
./bin/mcli config set cache.ttl -1s; echo $?                                # 2, value unchanged
```

## Scenario 9 — Passthrough & built-ins (clarification 2)

In the session: `cd /tmp`, `ls | head -1`, `git --version` → run via shell, no suggestions;
`exit` leaves.

## Diagnostics

`./bin/mcli doctor` → config OK, plugins verified, binaries found/missing, probe latency, counters.
