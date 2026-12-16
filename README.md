# mcli

An interactive terminal session that helps you use `docker` and `kubectl` faster. As you
type, it completes subcommands, flags and the real names of your containers, pods and
namespaces. After each command it suggests the next one, for example the logs of the pod
that is crash-looping right now.

- **No LLM.** Suggestions come from lightweight statistics and lexical search over
  declarative plugin catalogs, plus live data from your own CLIs. Nothing generative runs,
  and there are no API keys.
- **Fully local.** Your history and learned preferences never leave your machine.
  Secrets are redacted before anything is stored.
- **Safe.** A suggestion only fills the input line. Nothing runs until you press Enter.
- **Single static binary**, installed with Homebrew.

```text
$ mcli
mcli 0.1.0 · plugins: [docker 1.0.0 kubectl 1.0.0] · type `help` for keys, `exit` to leave
mcli ~/shop ❯ kubectl get pods
NAME                  READY   STATUS             RESTARTS
api-7f9c6d5b4-x2k8p   0/1     CrashLoopBackOff   7
web-1                 1/1     Running            0
mcli ~/shop ❯ █
next:
  [1] kubectl logs --previous api-7f9c6d5b4-x2k8p -n shop  — pod api-7f9c6d5b4-x2k8p is in CrashLoopBackOff
  [2] kubectl describe pod api-7f9c6d5b4-x2k8p -n shop     — pod api-7f9c6d5b4-x2k8p is in CrashLoopBackOff
  Alt+1..5 fills the line · Enter runs it
```

## Install

```sh
brew install italo-batista/tap/mcli
mcli init            # choose the CLIs you want help with (docker, kubectl)
mcli                 # start the interactive session
```

### Build from source

You need Go ≥ 1.27.

```sh
git clone https://github.com/italo-batista/mcli && cd mcli
make build           # → bin/mcli (CGO disabled, static)
make test            # go test -race ./...
```

## Commands

| Command | What it does |
|---------|--------------|
| `mcli` / `mcli shell` | Start the interactive session (needs a terminal) |
| `mcli init [--plugins docker,kubectl] [--yes]` | Pick which CLIs to assist; installs or removes plugins |
| `mcli add plugin <name>[@version]` | Install a plugin from the registry (verified with SHA-256 and semver) |
| `mcli add plugin --file <pkg.json> --sha256 <hex>` | Install a local package (offline) with the same verification |
| `mcli list plugins [--json]` | Installed plugins and the ones available in the registry |
| `mcli update plugins [name…]` | Upgrade plugins to the latest compatible version |
| `mcli remove plugin <name>` | Uninstall a plugin (learned history is kept) |
| `mcli config get [key]` / `config set <key> <value>` / `config list` | Persistent settings |
| `mcli history clear [--yes]` | Delete local history and learned personalization |
| `mcli doctor [--json]` | Health checks: config, plugins, binaries, probe dry run, local latency |
| `mcli version` | Version, commit, build date, plugin API version |

Exit codes: `0` ok · `1` error · `2` usage · `3` network · `4` verification failed ·
`5` not found.

### Settings

| Key | Default | Meaning |
|-----|---------|---------|
| `recommender.model` | `default` | Recommendation model. v1 ships `default`; the setting is ready for more models later |
| `registry.url` | GitHub release `registry` | Plugin index URL (https, localhost http, or `file://`) |
| `cache.ttl` | `5s` | How long discovered entities are considered fresh (1s–10m) |
| `probe.timeout` | `1500ms` | Upper bound for each discovery command (100ms–30s) |
| `suggestions.max` | `5` | Number of next-command suggestions (1–5) |
| `history.enabled` | `true` | Record sanitized history and learn from it locally |

## Inside the session

| Key | Action |
|-----|--------|
| typing | ghost text shows the best completion; a dropdown lists the alternatives |
| `Tab`, `→` or `End` at the end of the line | accept the completion (only fills the line) |
| `↑` / `↓` | move in the dropdown; with no dropdown, browse history |
| `Esc` | close the dropdown |
| `Alt+1..5` | fill the line with a numbered next-command suggestion |
| `Enter` | run exactly what is on the line |
| `Ctrl-C` | clear the line (while a command runs, it goes to that command) |
| `Ctrl-D` | exit on an empty line |
| `Ctrl-L` | clear the screen |

- Commands of active plugins run directly in a pseudo-terminal, so interactive commands such
  as `docker exec -it`, `kubectl logs -f` and `kubectl port-forward` work normally.
- Everything else (`ls`, pipes, redirections, other tools) is passed to your `$SHELL -c`.
- `cd`, `clear`, `help`, `exit` and `quit` are built-ins.
- If the Docker daemon or the cluster cannot be reached, you see a short notice. Completion
  of subcommands and flags keeps working. The notice clears by itself once the daemon or
  cluster is reachable again.
- Plugins added or removed in another terminal take effect in running sessions within
  about two seconds.

## How suggestions work

The `default` model, `internal/recommender/defaultmodel`, combines several signals:

- **Transitions:** what usually follows the previous command and its exit status. These
  start from priors computed offline from public workflows (`training/`) and are smoothed
  with your own local counts, so they adapt to your habits.
- **Diagnostic boosts:** templates such as `logs` and `describe` get a boost when an entity
  is failing (CrashLoopBackOff, ImagePullBackOff, `Exited (1)`, …), and when an error
  signal shows up in the last output.
- **Slot filling:** templates are filled with real names from the entity cache: failing
  entities first, then the ones you used most recently.
- **Completions:** prefix matching, the prior's probability mass, live entities, and BM25
  search over template descriptions.

Offline evaluation on held-out public sessions gives these cold-start Hit@3 scores:
docker 0.65 and kubectl 0.54. For a user who repeats their workflows they rise to 0.87
and 0.77. See `internal/recommender/defaultmodel/eval_test.go`.

## Plugins and the registry

Plugins are **declarative JSON packages**, never code. A package contains:

- the command catalog;
- suggestion templates;
- read-only discovery probes, i.e. the exact argv to run, such as
  `kubectl get pods -n {scope} -o json`;
- failure rules;
- error extractors;
- priors.

Every package is checked with SHA-256 against the registry index and with plugin API
semver before it is activated. The checksum is checked again whenever it is loaded.
Installs are atomic. The official packages live in `registry-seed/`, and the package
format is described in `registry-seed/README.md`.

## Privacy and data

| What | Where (XDG, or `$MCLI_HOME`) |
|------|------------------------------|
| settings | `~/.config/mcli/config.yaml` |
| plugins, history (sanitized), learned profile | `~/.local/share/mcli/` |
| log (rotating, JSON) and local metrics | `~/.local/state/mcli/` |
| cached registry index | `~/.cache/mcli/` |

Directories are `0700` and files `0600`. Before a command line is stored, tokens,
passwords, keys and high-entropy strings are replaced with `<redacted>`. The only network
access is to the plugin registry, and only during `init`, `add`, `list` and `update`.
Telemetry is never sent anywhere.

## Troubleshooting

- `mcli doctor` shows what is wrong and what to do next.
- `mcli --debug` writes verbose logs. The log path is shown by `mcli doctor`.
- Offline install: `mcli add plugin --file kubectl-1.0.0.json --sha256 <hex>`.
- No live names? Check the binary with `which kubectl` and the cluster with
  `kubectl get pods`. Completions of commands and flags still work without them.

## Documentation

- Architecture: [docs/architecture/v0.1.0.md](docs/architecture/v0.1.0.md)
- Releasing: [docs/releasing.md](docs/releasing.md)
- Specification and plan: [specs/001-cli-assistant-v1](specs/001-cli-assistant-v1)

## License

GPL-3.0 — see [LICENSE](LICENSE).
