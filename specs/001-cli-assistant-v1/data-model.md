# Data Model: mcli v1

Types live in `internal/core` unless noted. Persistence formats are in [contracts/](contracts/).

## PluginPackage (declarative, remote)

| Field | Type | Rules |
|-------|------|-------|
| `plugin_api_version` | int | MUST equal the binary's supported major (v1: `1`) |
| `name` | string | `^[a-z][a-z0-9-]{1,31}$`, unique in registry |
| `version` | semver string | valid semver (`v` prefix optional) |
| `description` | string | ≤ 200 chars |
| `binary` | string | target executable name, `^[a-zA-Z0-9._-]+$` (no path separators) |
| `catalog` | Catalog | required |
| `probes` | []ProbeDef | `argv[0]` MUST equal `binary` |
| `context_probes` | []ProbeDef | e.g. active kube context/namespace |
| `failure_rules` | []FailureRule | |
| `error_extractors` | []ErrorExtractor | |
| `priors` | Priors | optional (cold-start empty ⇒ unigram from catalog order) |

Validation: strict decoding (unknown fields rejected) + semantic checks (regexes compile
as RE2, paths parse, template slots reference declared entity kinds, probe `argv[0] == binary`).

## Catalog

- `Command`: `name`, `aliases[]`, `description`, `subcommands[]`, `flags[]`, `args[]`,
  `signature_arg` (index of positional that joins the signature, e.g. kubectl resource type),
  `templates[]`.
- `Flag`: `name` (`--namespace`), `short` (`-n`), `description`, `takes_value` (bool),
  `value_kind` (entity kind or enum), `enum[]`.
- `Arg`: `name`, `kind` (entity kind like `container`, `pod`, `namespace`, `image`, or `enum`),
  `enum[]`, `repeatable`.
- `Template`: `text` with slots `{container}`, `{pod}`, `{namespace}`; `tags[]`
  (`diagnostic`, `destructive`, `interactive`); `description`.
  Signature of a template = its command path + signature positional.

## Entity

| Field | Type | Notes |
|-------|------|-------|
| `Plugin` | string | |
| `Kind` | EntityKind | `container`, `image`, `pod`, `namespace`, `context`, … (declared by plugin) |
| `Name` | string | |
| `Scope` | string | namespace for namespaced kinds, else empty |
| `State` | string | raw status (`running`, `CrashLoopBackOff`, `Exited (1) …`) |
| `Failing` | bool | set by FailureRules |
| `Attrs` | map[string]string | extra extracted fields |
| `SeenAt` | time | freshness |

Cache key `(plugin, kind, scope)`; entry has `Entities`, `FetchedAt`, `Err` (ProbeError class),
`Refreshing`. Lifecycle: `empty → fresh → stale(TTL elapsed) → refreshing → fresh|error`.
`Get` returns cached data in any state; never blocks.

## SessionContext

`WorkDir`, `LastCommand *ExecutedCommand`, `ActiveContext` (map plugin → {context, namespace}),
`Entities` view (read-only handle to the entity manager), `Signals []Signal`, `SessionID`.

`ExecutedCommand`: `Line` (sanitized), `Plugin` (empty for passthrough), `Signature`, `Args`,
`ExitCode`, `ExitClass` (`ok`/`err`), `Duration`, `OutputTail` (≤ 64 KiB, in memory only — never
persisted), `StartedAt`.

## Suggestion

`Text` (filled command), `Template`, `Signature`, `Score` float64, `Reason` (short human text,
e.g. "pod api-7f… is in CrashLoopBackOff"), `Kind` (`next` | `completion`), `Replace` (byte range
of input replaced, completions only).

## CompletionRequest

`Line`, `Cursor`, `Tokens` (parsed), `Plugin`, `Node` (catalog node reached), `Expect`
(`subcommand` | `flag` | `flag_value(kind)` | `arg(kind)`), `Prefix`, `Session`.

## CommandEvent (recommender input)

`PrevSignature`, `PrevExitClass`, `Signature`, `EntityRefs[]` (kind+name used), `At`.

## UserProfile (local, `profile.json`)

| Field | Type |
|-------|------|
| `schema_version` | int (1) |
| `model` | string (`default`) |
| `transitions` | map[`prev|exitclass`] → map[`next`] → count (float64) |
| `unigrams` | map[signature] → count |
| `entity_recency` | map[`plugin/kind/name`] → last-used unix time (capped 2 000) |
| `updated_at` | time |

Merge rule: counts add; recency takes max. Flush under `flock`.

## HistoryRecord (local, `history.jsonl`)

`ts`, `session`, `line` (sanitized), `plugin`, `signature`, `exit_class`, `duration_ms`.
Capped at 10 000 lines. Cleared by `mcli history clear` (also truncates `profile.json` user counts).

## InstalledPlugin (local, `installed.json`)

`name`, `version`, `sha256`, `plugin_api_version`, `installed_at`, `source` (`registry` | `file`),
`active` (bool). The package itself lives at `plugins/<name>.json`.
Install state machine: `download(temp) → verify sha256 → parse+validate → write plugins/<name>.json.tmp
→ rename → update installed.json (atomic)`; any failure before final rename leaves previous state.

## RegistryIndex (remote, cached)

`schema_version`, `generated_at`, `plugins[] {name, description, versions[] {version,
plugin_api_version, url, sha256, size}}`.

## Config (`config.yaml`)

| Key | Type | Default | Validation |
|-----|------|---------|------------|
| `recommender.model` | string | `default` | registered strategy name |
| `registry.url` | URL | official index URL | https, or http://localhost, or file:// |
| `cache.ttl` | duration | `5s` | 1s ≤ v ≤ 10m |
| `probe.timeout` | duration | `1500ms` | 100ms ≤ v ≤ 30s |
| `suggestions.max` | int | 5 | 1–5 (matches Alt+1..5) |
| `history.enabled` | bool | true | |

`schema_version: 1` at top. Unknown keys preserved on read, rejected on `config set`.

## Local Metrics (`metrics.json`)

`counters[]{component, operation, provider, status, value}`,
`histograms[]{component, operation, provider, buckets_ms[], counts[], sum_ms, count}`.
