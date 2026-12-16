# Contract: Plugin package & registry index (plugin_api_version 1)

Authoritative validation is the Go strict decoder + `Validate()` in `internal/plugin` and
`internal/registry`. An informative JSON Schema for authors is published at
`registry-seed/schema/plugin-package.schema.json`.

## Registry index (`index.json`)

```json
{
  "schema_version": 1,
  "generated_at": "2026-12-16T00:00:00Z",
  "plugins": [
    {
      "name": "kubectl",
      "description": "Kubernetes CLI assistance",
      "versions": [
        {
          "version": "1.0.0",
          "plugin_api_version": 1,
          "url": "kubectl-1.0.0.json",
          "sha256": "9f2c…64 hex…",
          "size": 48213
        }
      ]
    }
  ]
}
```

Rules: `url` absolute (https) or relative to the index URL; `size` ≤ 5 MiB; the client rejects
a package whose SHA-256 of the exact downloaded bytes ≠ `sha256`, or whose embedded
`plugin_api_version`/`name`/`version` differ from the index entry.

## Plugin package (`<name>-<version>.json`)

```json
{
  "plugin_api_version": 1,
  "name": "kubectl",
  "version": "1.0.0",
  "description": "Kubernetes CLI assistance",
  "binary": "kubectl",
  "catalog": {
    "commands": [
      {
        "name": "get",
        "description": "Display one or many resources",
        "args": [{ "name": "resource", "kind": "enum", "enum": ["pods", "deployments", "namespaces", "services"] }],
        "signature_arg": 0,
        "flags": [
          { "name": "--namespace", "short": "-n", "takes_value": true, "value_kind": "namespace",
            "description": "Namespace scope" },
          { "name": "--output", "short": "-o", "takes_value": true, "enum": ["json", "yaml", "wide", "name"] }
        ]
      },
      {
        "name": "logs",
        "description": "Print the logs for a container in a pod",
        "args": [{ "name": "pod", "kind": "pod" }],
        "flags": [{ "name": "--follow", "short": "-f", "description": "Stream logs" }]
      }
    ],
    "templates": [
      { "text": "kubectl logs {pod} -n {namespace}", "tags": ["diagnostic"] },
      { "text": "kubectl describe pod {pod} -n {namespace}", "tags": ["diagnostic"] },
      { "text": "kubectl get pods -n {namespace}" }
    ]
  },
  "context_probes": [
    { "kind": "context", "argv": ["kubectl", "config", "view", "--minify", "-o", "json"],
      "format": "json", "items": "contexts[]",
      "fields": { "name": "name", "namespace": "context.namespace" } }
  ],
  "probes": [
    { "kind": "pod", "scoped": true,
      "argv": ["kubectl", "get", "pods", "-n", "{scope}", "-o", "json"],
      "format": "json", "items": "items[]",
      "fields": { "name": "metadata.name", "scope": "metadata.namespace",
                  "state": "status.containerStatuses[].state.waiting.reason",
                  "phase": "status.phase" } },
    { "kind": "namespace", "argv": ["kubectl", "get", "namespaces", "-o", "json"],
      "format": "json", "items": "items[]", "fields": { "name": "metadata.name" } }
  ],
  "failure_rules": [
    { "kind": "pod", "field": "state", "op": "in",
      "values": ["CrashLoopBackOff", "Error", "ImagePullBackOff", "ErrImagePull", "CreateContainerConfigError", "OOMKilled"] },
    { "kind": "pod", "field": "phase", "op": "in", "values": ["Failed"] }
  ],
  "error_extractors": [
    { "signal": "not_found", "pattern": "(?i)Error from server \\(NotFound\\)",
      "boost": ["kubectl get pods -n {namespace}"] }
  ],
  "priors": {
    "schema_version": 1,
    "source": { "generator": "training/priors.py", "inputs_sha256": "…" },
    "unigrams": { "kubectl get pods": 120, "kubectl logs": 80 },
    "transitions": { "kubectl get pods|ok": { "kubectl logs": 40, "kubectl describe pod": 25 } }
  }
}
```

Constraints:
- `probes[].argv[0]` and `context_probes[].argv[0]` MUST equal `binary`. The only substitution is
  `{scope}` (replaced by a validated namespace name `^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`), always as
  a whole argv element; no shell is ever used.
- `pattern`s are RE2 (Go `regexp`), max 512 chars.
- Paths: segments `[A-Za-z0-9_-]+`, optional `[]` or `[N]`; max depth 12.
- `format`: `json` | `jsonl` | `lines` (with `regex` having named groups instead of `items/fields`).
- Template slots MUST be declared entity kinds of this plugin or `namespace`.
- Unknown top-level fields are rejected (strict decoding) for `plugin_api_version` 1.
- Docker example probe: `["docker","ps","-a","--format","{{json .}}"]`, `format: jsonl`,
  fields `name: Names`, `state: Status`; failure rule `{"field":"state","op":"matches",
  "pattern":"^Exited \\([1-9][0-9]*\\)"}` and `State == "dead"|"restarting"`.

## Registry seed layout (`registry-seed/`)

```
registry-seed/
├── README.md                  # publishing format & process
├── plugins/
│   ├── docker/{plugin.json, priors.json}
│   └── kubectl/{plugin.json, priors.json}
└── dist/                      # generated: <name>-<version>.json + index.json (gitignored)
```

`go run ./tools/registry-build -in registry-seed/plugins -out registry-seed/dist -base-url <url>`
merges `priors.json` into `plugin.json`, validates, writes packages and `index.json` with SHA-256.
Publishing: CI uploads `dist/*` as assets of the GitHub release tagged `registry`.
