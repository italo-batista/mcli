# Feature Specification: mcli v1 — Interactive CLI Assistant

**Feature Branch**: `001-cli-assistant-v1`

**Created**: 2026-12-16

**Status**: Draft

**Input**: User description: "v1 of a Go CLI tool, installable via Homebrew, offering its own
interactive session (REPL/TUI in the style of `claude`) that makes other CLIs (such as `docker`
and `kubectl`) easier to use through contextual autocomplete and next-command suggestions without
any LLM. Journeys: setup and plugin management (`init`, `add plugin`, `list plugins`,
`update plugins`, `remove plugin`) from a remote registry; interactive session with proactive
next-command suggestions and real-time contextual autocomplete; active entity discovery against
the target CLIs with short-lived cache and graceful degradation; a single `default` recommendation
model with public cold-start knowledge plus local personalization; persistent configuration
(`config get`/`config set`)."

## Clarifications

### Session 2026-12-16

- Q: How does the user accept a suggestion inside the interactive session? → A: Inline ghost
  text for the best candidate (→ or Tab accepts) plus a dropdown list navigated with Tab/↑/↓;
  post-command suggestions are numbered and Alt+1..5 fills one in. Accepting only fills the input
  line; Enter executes.
- Q: What happens with plain shell commands or tools without an installed plugin? → A: Transparent
  passthrough via the user's shell, without suggestions or learning; `cd`, `exit`, `clear`, and
  `help` are session built-ins (`cd` changes the session's working directory).
- Q: What is the fallback when `add plugin` runs offline or the target binary is missing? → A:
  Offline install fails with an actionable message leaving state intact; a local package can be
  installed with `add plugin --file <package> --sha256 <checksum>` after the same verification. If
  the target binary is missing, the plugin installs with a warning and entity discovery stays
  disabled until the binary appears on the PATH.
- Q: How are interactive/long-running commands (`logs -f`, `exec -it`, `port-forward`) handled? →
  A: The session suspends its editor and hands the full terminal to the child process; Ctrl-C and
  other signals go to the child only; on exit the terminal is restored, the command is recorded
  for learning like any other, and next-command suggestions are shown.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Set up the assistant for the tools I use (Priority: P1)

After installing mcli, a developer runs `init`, sees which tool plugins are available in the
remote plugin registry, and selects the ones they want help with (e.g. only `docker`). mcli
downloads the selected plugin packages, verifies their integrity and compatibility, and activates
them. From then on, mcli only assists with active tools.

**Why this priority**: Nothing else works without at least one verified, active plugin. It is the
entry point of every user journey.

**Independent Test**: On a clean machine, run `init`, choose `docker`, then run `list plugins`:
`docker` is shown as installed and active, `kubectl` as available but not installed.

**Acceptance Scenarios**:

1. **Given** a fresh installation with no plugins, **When** the user runs `init` and selects
   `docker`, **Then** the docker plugin is downloaded, verified, and reported as active, and the
   user is told how to start the interactive session.
2. **Given** a registry entry whose package content does not match its published checksum,
   **When** the user tries to install it, **Then** installation is refused with an actionable
   message and no partial plugin remains active.
3. **Given** a plugin built for an incompatible plugin format version, **When** the user tries to
   install it, **Then** installation is refused with a message explaining the incompatibility and
   suggesting to upgrade mcli.
4. **Given** `init` was already completed, **When** the user runs `init` again, **Then** the
   current selection is shown pre-selected and the user can change it without losing local
   personalization data.

---

### User Story 2 - Run target commands in the interactive session and get the next step (Priority: P1)

The developer launches mcli without arguments (or with `shell`) and enters mcli's own interactive
session. They type commands for supported tools (e.g. `docker ps`, `kubectl get pods`), see the
normal output in the terminal, and right after each command finishes mcli proactively proposes the
most likely next commands, already filled in with real entity names from their environment
(e.g. after `docker ps`, `docker logs <a real container>`).

**Why this priority**: This is the core value proposition — reducing the effort of figuring out
and typing the next command.

**Independent Test**: With the docker plugin active and a fake/real Docker environment containing
one running container, run `docker ps` inside the session and verify that a `docker logs
<that-container>` suggestion appears among the top suggestions and can be accepted and executed
only after explicit confirmation.

**Acceptance Scenarios**:

1. **Given** an active docker plugin and a running container named `api`, **When** the user runs
   `docker ps` in the session, **Then** the output is shown unchanged and suggestions such as
   `docker logs api` appear after the output.
2. **Given** an active kubectl plugin and a pod in `CrashLoopBackOff` in the active namespace,
   **When** the user runs `kubectl get pods`, **Then** the top suggestion is `kubectl logs
   <failing-pod> -n <namespace>` or `kubectl describe pod <failing-pod> -n <namespace>` with the
   real failing pod name.
3. **Given** a suggestion is displayed, **When** the user does nothing or keeps typing, **Then**
   the suggestion is never executed; it runs only after the user explicitly accepts it and
   confirms execution.
4. **Given** only the docker plugin is active, **When** the user runs any command, **Then** no
   `kubectl` command ever appears among suggestions.
5. **Given** a target command fails (non-zero exit), **When** the plugin recognizes the error
   (e.g. "no such container"), **Then** suggestions favour corrective commands (e.g. listing the
   available containers).

---

### User Story 3 - Contextual autocomplete while typing (Priority: P2)

While typing inside the session, the developer gets real-time completions for subcommands, flags,
and real entity names (containers, images, pods, namespaces) of active tools, ranked by
relevance to what they typed and to their own usage history.

**Why this priority**: Large daily productivity gain, but the session already provides value with
post-command suggestions alone.

**Independent Test**: With kubectl active and cached pods `web-1` and `worker-2`, type `kubectl
logs w` and verify both pods are offered, ordered by relevance, within an imperceptible delay, and
that typing never freezes even if the cluster is unreachable.

**Acceptance Scenarios**:

1. **Given** kubectl is active, **When** the user types `kubectl ge`, **Then** `get` is offered as
   a completion.
2. **Given** kubectl is active and the active namespace has pods `web-1` and `worker-2`, **When**
   the user types `kubectl logs w`, **Then** both pod names are offered.
3. **Given** the Docker daemon is stopped, **When** the user types `docker logs `, **Then** typing
   remains responsive, subcommand/flag completions still work, and a non-blocking notice says
   entity names are unavailable.
4. **Given** the user typed `docker run --`, **When** completions are shown, **Then** they include
   the plugin's documented flags with short descriptions.

---

### User Story 4 - Suggestions adapt to my own workflow (Priority: P2)

From the first use, suggestions reflect common public workflows for each tool (cold start). As the
developer keeps using the session, mcli learns locally from their executed commands and gradually
ranks their habitual next commands higher — without any data leaving the machine.

**Why this priority**: Personalization makes suggestions increasingly accurate, but cold-start
suggestions already deliver value.

**Independent Test**: Starting from cold-start, repeatedly run the sequence `docker ps` →
`docker stats` in the session; verify that `docker stats` rises to the top suggestion after
`docker ps`, and that a history containing `--password=secret123` is stored without the secret.

**Acceptance Scenarios**:

1. **Given** a newly installed plugin and no local history, **When** the user runs `docker ps`,
   **Then** suggestions come from the plugin's prior public knowledge.
2. **Given** the user repeatedly follows `docker ps` with `docker stats`, **When** they run
   `docker ps` again, **Then** `docker stats` ranks higher than before.
3. **Given** the user ran a command containing a token or password, **When** history is persisted,
   **Then** the secret value is replaced by a placeholder and never written to disk.
4. **Given** the user wants a fresh start, **When** they clear their local learning data, **Then**
   suggestions revert to cold-start behaviour.

---

### User Story 5 - Manage plugins over time (Priority: P2)

The developer can add (`add plugin kubectl`), list (`list plugins`: installed and available),
update (`update plugins`), and remove (`remove plugin <name>`) plugins at any time. Changes take
effect immediately for the next session and for an already running session at its next prompt.

**Why this priority**: Needed to evolve the setup, and directly referenced by the acceptance
criteria, but builds on Story 1.

**Independent Test**: With only docker installed, run `add plugin kubectl`; verify checksum
validation, that kubectl suggestions now appear, then `remove plugin kubectl` and verify they
disappear.

**Acceptance Scenarios**:

1. **Given** only docker is installed, **When** the user runs `add plugin kubectl`, **Then** the
   package is downloaded, its checksum validated, and Kubernetes suggestions become available
   immediately.
2. **Given** installed plugins with newer compatible versions in the registry, **When** the user
   runs `update plugins`, **Then** each is upgraded atomically, and a failed update keeps the
   previous working version.
3. **Given** a plugin is installed, **When** the user runs `remove plugin <name>`, **Then** its
   commands no longer appear in suggestions or completions.
4. **Given** the registry is unreachable, **When** the user runs `list plugins`, **Then**
   installed plugins are still listed and the user is told the available list could not be
   fetched.
5. **Given** the user runs `add plugin foo` for a name not in the registry, **Then** the command
   fails with a message listing similar available names.

---

### User Story 6 - Persistent configuration (Priority: P3)

The developer inspects and changes persistent settings with `config get` / `config set`, including
the recommendation model (`recommender.model`, only `default` in v1), the plugin registry URL, and
the entity cache lifetime. Settings persist between sessions.

**Why this priority**: Sensible defaults make configuration optional for most users in v1.

**Independent Test**: Run `config set cache.ttl 10s`, start a new session, run `config get
cache.ttl`, and verify `10s`.

**Acceptance Scenarios**:

1. **Given** default configuration, **When** the user runs `config set registry.url <url>` and
   restarts mcli, **Then** `config get registry.url` returns the new URL and it is used by plugin
   commands.
2. **Given** v1, **When** the user runs `config set recommender.model other`, **Then** the change
   is refused with a message listing available models (`default`).
3. **Given** an invalid value (e.g. negative TTL or malformed URL), **When** it is set, **Then**
   it is rejected with an explanation and the previous value is kept.
4. **Given** any configuration key, **When** the user runs `config get` without a key, **Then** all
   settings with their current values are listed.

### Edge Cases

- The target binary (`docker`/`kubectl`) is not installed locally when its plugin is added or
  used: the plugin installs, the user is warned, and entity discovery stays disabled until the
  binary is found on the PATH (re-checked at session start and before each discovery refresh).
- Docker daemon stopped or Kubernetes cluster/context unreachable: suggestions fall back to the
  catalog and history; a non-blocking notice explains why entity names are missing.
- Docker daemon or cluster becomes reachable again mid-session: the next successful refresh
  restores entity suggestions and clears the notice automatically, with no user action.
- Entity discovery is slower than the allowed timeout: the attempt is abandoned and stale cached
  values (if any) are used and marked as possibly outdated.
- No internet during `init`/`add plugin`/`update plugins`: the operation fails with an actionable
  message (mentioning `add plugin --file`); already installed plugins and the session keep working
  fully offline.
- Interrupted download or power loss during install/update: no half-installed plugin becomes
  active; the previous state remains.
- Long-running or interactive target commands (`docker logs -f`, `docker exec -it`,
  `kubectl port-forward`): they receive full terminal control; Ctrl-C stops the target command, not
  the session; the terminal is fully restored afterwards and suggestions are shown.
- The user types a plain shell command or a command for a tool without an installed plugin (e.g.
  `ls`, `git status`, pipes/redirections): it runs transparently through the user's shell, with no
  suggestions and no learning.
- Ctrl-C at an empty prompt clears the line and does not exit; Ctrl-D on an empty line exits.
- Very large outputs (thousands of pods/containers): suggestions and completions remain responsive
  and are capped to a manageable number.
- Two mcli sessions open simultaneously: local learning data is not corrupted.
- Corrupted or manually edited configuration/plugin files: mcli reports the problem with the file
  path and a recovery step, instead of crashing.
- Pod names in a non-active namespace: completions use the namespace given in the typed command
  (`-n`) when present.

## Requirements *(mandatory)*

### Functional Requirements

**Setup and plugin management**

- **FR-001**: System MUST provide an `init` command that lists plugins available in the configured
  remote registry and lets the user select which to install.
- **FR-002**: System MUST provide `add plugin <name>`, `list plugins`, `update plugins`, and
  `remove plugin <name>` commands.
- **FR-003**: `list plugins` MUST show installed plugins (name, version, active state) and plugins
  available in the registry; it MUST still show installed plugins when the registry is unreachable.
- **FR-004**: System MUST verify every downloaded plugin package against the checksum published in
  the registry index and against its declared plugin format version compatibility before
  activation, and MUST refuse activation on any mismatch.
- **FR-005**: Plugin install, update, and removal MUST be atomic: on any failure the previous
  installed state remains intact and usable.
- **FR-005a**: When the registry is unreachable, install/update MUST fail with an actionable message;
  `add plugin --file <package> --sha256 <checksum>` MUST allow installing a local package after the
  same checksum and compatibility verification.
- **FR-005b**: When a plugin's target binary is not on the PATH, installation MUST succeed with a
  warning and entity discovery for that plugin MUST stay disabled until the binary is found.
- **FR-006**: Plugins MUST be declarative data (command catalog, entity discovery definitions,
  failure detection rules, prior knowledge); System MUST NOT execute code shipped inside a plugin.
- **FR-007**: Entity discovery definitions MUST only invoke the plugin's own declared target tool;
  System MUST show the user which discovery commands a plugin will run when it is installed.
- **FR-008**: System MUST only suggest and complete commands for tools whose plugins are installed
  and active.

**Interactive session**

- **FR-009**: Running mcli without an administrative subcommand, or with `shell`, MUST start the
  interactive session.
- **FR-010**: Inside the session, users MUST be able to type and execute commands of active tools
  and see their standard output and errors exactly as the tool produces them, including exit
  status.
- **FR-011**: After each executed command, System MUST display a short ranked list of suggested
  next commands (up to 5), filled with real entity names when available.
- **FR-012**: While the user types, System MUST offer real-time completions for subcommands,
  flags (with short descriptions), and entity names of active tools: the best candidate as inline
  ghost text (accepted with → or Tab) and the full ranked list in a dropdown (opened/cycled with
  Tab, navigated with ↑/↓, closed with Esc).
- **FR-012a**: Post-command suggestions MUST be numbered; Alt+1..5 MUST fill the chosen suggestion
  into the input line.
- **FR-013**: Accepting a suggestion or completion MUST only fill the input line; System MUST NEVER
  execute it until the user presses Enter on that line.
- **FR-014**: Interactive and long-running target commands MUST receive full terminal control
  (the session suspends its editor), signals such as Ctrl-C MUST be delivered only to the child
  process, and the session MUST restore the terminal state after they end, then record the command
  for learning and show next-command suggestions. Window resizes and Ctrl-\ MUST be forwarded to
  the child; Ctrl-Z (job control) is not supported in v1 and MUST NOT suspend the session.
- **FR-015**: The session MUST provide built-ins `exit` (also Ctrl-D on an empty line), `cd`
  (changes the session working directory used by subsequent commands), `clear`, and `help`
  (lists session controls and key bindings).
- **FR-015a**: Commands whose first word is not an active plugin's tool MUST be executed
  transparently through the user's shell, without suggestions and without being recorded for
  learning.

**Entity discovery**

- **FR-016**: Each plugin MUST be able to discover live entities of its tool (e.g. containers,
  images, pods, namespaces, current context/namespace) and their health state, by querying the
  locally installed tool.
- **FR-017**: Entity discovery MUST be bounded by a short timeout, cached for a configurable short
  lifetime, and refreshed in the background after relevant commands or cache expiry.
- **FR-018**: Typing and completions MUST never wait on entity discovery; when discovery is
  unavailable, System MUST degrade to catalog/history-based suggestions and show a non-blocking
  notice.
- **FR-019**: System MUST recognize failure states declared by the plugin (e.g. `Error`,
  `CrashLoopBackOff`, `ImagePullBackOff`, containers exited with non-zero code) and prioritize
  diagnostic commands (`logs`, `describe`, `inspect`) targeting the failing entity.

**Recommendation model**

- **FR-020**: System MUST expose exactly one recommendation model in v1, named `default`, selected
  through configuration; the selection mechanism MUST accept additional models in future versions
  without changing user-facing commands.
- **FR-021**: The `default` model MUST rank suggestions using the plugin's prior knowledge of
  common command transitions derived from public command data (cold start), combined with the
  user's local usage.
- **FR-022**: System MUST update the user's local transition and frequency data after each command
  executed in the session, so rankings adapt to the user's workflow.
- **FR-023**: Local usage data MUST never leave the user's machine and MUST be sanitized of common
  secret patterns (tokens, passwords, keys, credentials in URLs/env assignments) before being
  stored.
- **FR-024**: Users MUST be able to clear their local learning data.
- **FR-025**: Recommendations and completions MUST be computed entirely locally, without any
  generative AI service or paid external service.

**Configuration**

- **FR-026**: System MUST provide `config get [key]` and `config set <key> <value>` to read and
  change persistent settings, including at least `recommender.model`, `registry.url`, and
  `cache.ttl`.
- **FR-027**: System MUST validate configuration values and reject invalid ones without altering
  the stored value.
- **FR-028**: Configuration changes MUST persist across sessions and restarts.

**Errors and diagnostics**

- **FR-029**: Every error shown to the user MUST state what failed, the likely cause, and a next
  step.
- **FR-030**: System MUST keep a local diagnostic log and local counters of discovery, registry,
  and recommendation activity that the user can inspect; none of this data is transmitted.

### Key Entities

- **Plugin Package**: a versioned, declarative bundle for one target tool; contains metadata
  (name, version, compatible format version, target binary), command catalog, entity discovery
  definitions, failure detection rules, and prior transition knowledge.
- **Registry Index**: the remote list of available plugins with versions, download locations, and
  checksums.
- **Installed Plugin**: a verified plugin package on the user's machine with its active state.
- **Command Catalog**: subcommands, flags, argument types (which entity kind an argument expects),
  and short descriptions for one tool.
- **Entity**: a live object of a target tool (container, image, pod, namespace, context) with
  name, scope (e.g. namespace), health state, and freshness timestamp.
- **Session Context**: the state of the interactive session: last command, exit status, working
  directory, active context/namespace, and cached entities.
- **Suggestion**: a ranked candidate command (template plus filled entities) with a score and
  short reason.
- **Local Usage Profile**: the user's sanitized command history, frequencies, and transitions used
  for personalization.
- **Configuration**: persistent user settings (recommendation model, registry URL, cache lifetime,
  and future options).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A new user goes from installation to receiving their first contextual suggestion in
  under 3 minutes.
- **SC-002**: Completions appear while typing with no perceptible delay (under 50 ms for 95% of
  keystrokes), including when the Docker daemon or cluster is unreachable.
- **SC-003**: Post-command suggestions appear within 300 ms after the command output ends in 95% of
  cases.
- **SC-004**: When a failing pod exists in the active namespace, a `logs` or `describe` command for
  that pod is the top suggestion after `kubectl get pods` in 100% of test scenarios.
- **SC-005**: In a scripted evaluation over common Docker/Kubernetes workflows, the command the user
  actually runs next is among the top 3 suggestions at least 50% of the time at cold start, and
  measurably improves after personalization on repeated workflows.
- **SC-006**: 100% of tampered or incompatible plugin packages are refused, and in 100% of
  interrupted installs the previous plugin state remains usable.
- **SC-007**: 0 suggestions are ever executed without explicit user confirmation.
- **SC-008**: 0 known secret patterns from a reference test set appear in persisted local data.
- **SC-009**: After running and exiting any interactive or streaming target command, the session
  terminal is fully usable in 100% of tested cases.
- **SC-010**: Configuration values set by the user are preserved across 100% of restarts.

## Assumptions

- Target users are developers on macOS or Linux who already use `docker` and/or `kubectl` in a
  terminal; Windows is out of scope for v1.
- Distribution is via Homebrew and release downloads as a single self-contained executable
  (constitution Principle II); no other runtime is required on the user's machine.
- The remote registry is a static, publicly readable index plus downloadable packages (e.g. hosted
  as release assets); it requires no authentication in v1, and the default URL points to the
  project's official registry.
- External dependencies: the default registry URL requires a published GitHub release tagged
  `registry` (index + packages), and `brew install` requires the `italo-batista/homebrew-tap`
  repository; until they exist, users point `registry.url` to a local `file://` index.
- v1 ships official plugins for `docker` and `kubectl` only; third-party plugin authoring is
  documented but not curated.
- Prior knowledge is produced offline from public command data and bundled in each plugin package;
  its production pipeline is a development concern, not a runtime feature.
- Default entity cache lifetime is a few seconds (e.g. 5 s) and discovery timeout is around 1–2 s;
  both are configurable.
- Resource charts (future `MetricsProvider` usage) and multiple recommendation models are out of
  scope for v1 but the design must not preclude them.
- Outside the interactive session, integration with the user's regular shell (e.g. zsh completion)
  is out of scope for v1.
