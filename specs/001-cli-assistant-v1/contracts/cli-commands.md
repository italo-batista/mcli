# Contract: mcli command-line interface

Global flags: `--debug` (verbose log), `--home <dir>` (overrides `MCLI_HOME`; for tests).
Exit codes: `0` ok · `1` generic error · `2` usage error · `3` network/registry unreachable ·
`4` verification failed (checksum/compatibility/schema) · `5` not found (plugin/key).

| Command | Behaviour | Output |
|---------|-----------|--------|
| `mcli` / `mcli shell` | Starts interactive session. If no plugin installed, prints hint to run `mcli init` and still starts (passthrough only). Requires a TTY; otherwise exits 2. | TUI |
| `mcli init [--plugins a,b] [--yes]` | Fetches index, multi-select prompt (pre-selects installed); installs selected, removes deselected after confirmation. `--plugins` makes it non-interactive. | per-plugin status lines |
| `mcli add plugin <name>[@version]` | Install/upgrade from registry. | `✓ installed docker 1.0.0 (sha256 ab12…)` + probe commands list + warning if binary missing |
| `mcli add plugin --file <path> --sha256 <hex>` | Install local package with same verification. | same |
| `mcli list plugins [--json]` | Installed (name, version, active, binary found) + available (latest compatible). Offline: installed + cached index marked stale, exit 0 with warning. | table / JSON |
| `mcli update plugins [name…]` | Upgrades each to latest compatible; per-plugin atomic; continues on error; non-zero exit if any failed. | per-plugin lines |
| `mcli remove plugin <name>` | Deletes package + installed entry; keeps learning data. | confirmation line |
| `mcli config get [key]` | Value of key, or all keys `key = value` sorted. | text |
| `mcli config set <key> <value>` | Validate then persist atomically. Invalid → exit 2, previous value kept. | `key = value` |
| `mcli config list` | Alias of `config get` with no key, includes defaults marker. | text |
| `mcli history clear [--yes]` | Deletes history and personalization counts (priors kept). | confirmation |
| `mcli doctor [--json]` | Health checks + local metrics snapshot. | report |
| `mcli version` | Version, commit, build date, plugin API version. | text |

## Interactive session key bindings

| Key | Action |
|-----|--------|
| typing | updates ghost text (best completion) and dropdown candidates (debounced 30 ms) |
| `→` / `End` at end of line, `Tab` with ghost text | accept ghost text (fills line) |
| `Tab` (no ghost / again) | open dropdown / cycle forward; `Shift-Tab` cycles back |
| `↑` / `↓` | navigate dropdown when open; otherwise history navigation |
| `Esc` | close dropdown |
| `Alt+1..5` | fill numbered post-command suggestion N into the line |
| `Enter` | execute current line (never anything else) |
| `Ctrl-C` | clear line (session never exits on Ctrl-C) |
| `Ctrl-D` on empty line | exit |
| `Ctrl-L` | clear screen |

Built-ins: `exit`, `quit`, `cd [dir]`, `clear`, `help`.
Execution routing: first word = binary of an active plugin AND no shell operators → plugin path
(PTY exec with argv, learn, suggest). Otherwise → `$SHELL -c line` in PTY (no learning, no
suggestions).

Post-command suggestion rendering (after output, before prompt):

```
  suggestions  1 kubectl logs api-7f9c -n shop      pod in CrashLoopBackOff
               2 kubectl describe pod api-7f9c -n shop
               3 kubectl get events -n shop
❯ _
```
