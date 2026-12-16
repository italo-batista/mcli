# Contract: Local persisted files

Root resolution: `MCLI_HOME` (if set: `config/`, `data/`, `state/`, `cache/` under it), else XDG:
`$XDG_CONFIG_HOME|~/.config`/mcli, `$XDG_DATA_HOME|~/.local/share`/mcli,
`$XDG_STATE_HOME|~/.local/state`/mcli, `$XDG_CACHE_HOME|~/.cache`/mcli.
Dirs `0700`, files `0600`, atomic writes (temp + fsync + rename), advisory lock `<dir>/.lock`.

## `config/config.yaml`

```yaml
schema_version: 1
recommender:
  model: default
registry:
  url: https://github.com/italo-batista/mcli/releases/download/registry/index.json
cache:
  ttl: 5s
probe:
  timeout: 1500ms
suggestions:
  max: 5
history:
  enabled: true
```

## `data/installed.json`

```json
{ "schema_version": 1,
  "plugins": [ { "name": "docker", "version": "1.0.0", "sha256": "…", "plugin_api_version": 1,
                 "installed_at": "2026-12-16T12:00:00Z", "source": "registry", "active": true } ] }
```

## `data/plugins/<name>.json` — verbatim verified package bytes.

## `data/profile.json`

```json
{ "schema_version": 1, "model": "default",
  "transitions": { "docker ps|ok": { "docker logs": 7, "docker stats": 3 } },
  "unigrams": { "docker ps": 12 },
  "entity_recency": { "docker/container/api": 1765886400 },
  "updated_at": "2026-12-16T12:00:00Z" }
```

## `data/history.jsonl` — one sanitized record per line

```json
{"ts":"2026-12-16T12:00:00Z","session":"s-3f2a","line":"docker login -p <redacted> reg.io","plugin":"docker","signature":"docker login","exit_class":"ok","duration_ms":812}
```

## `state/mcli.log` — slog JSON lines; `state/metrics.json` — see data-model.md.

## `cache/index.json` — last successfully fetched registry index + `fetched_at`.
