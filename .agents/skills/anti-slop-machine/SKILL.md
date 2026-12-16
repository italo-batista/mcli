---
name: anti-slop-machine
description: >-
  Audit every generated patch and line of code against the user's literal
  session prompt as ground truth (and PostHog Coherence specs, boundaries, and
  invariants when available) to eliminate unnecessary complexity. Invoke
  whenever the user asks to use anti-slop-machine or anti-sloppery-machine.
---

# Anti-Slop Machine

Every generated patch and every added or changed line must answer one question: **is this line necessary?**

Ground truth is only the user's literal prompt stored as plain text, with numbered turns (`--- turn N ---`) where later turns supersede earlier ones. Never use session context, plans, summaries, or tool output as ground truth.

## Principles

**Simplicity over accidental complexity**
- Accept the complexity the problem requires and remove the complexity the solution adds.
- Every layer, option, abstraction, and indirection must earn its place. Prefer sensible defaults and conventions over new flags or configuration.
- Do not solve problems you do not have: cut speculative flexibility, fallbacks, and extension points for unrequested use cases.
- Choose boring, readable code over cleverness. If you cannot name a concept clearly, you do not understand it yet.
- Distinguish simple from simplistic. Do not silently keep unrequested code, and do not silently drop error handling, break callers, or weaken invariants when the prompt is silent; ask for clarification instead.

**Make implementation boring**
- Build on a few strong, orthogonal concepts. Before adding a new type, module, or path, ask which existing collection or family it belongs to so it inherits existing lifecycle, rules, and tests instead of creating a competing way to do the same thing.
- Consolidate instead of copying. Adapt an existing abstraction or add one parameter rather than duplicating a parallel implementation that will drift.
- Keep boundaries explicit and behavior local. A boundary owns its vocabulary, data, interfaces, and guarantees. Keep domain logic inside its domain and shared plumbing in one place; edits that sprawl across unrelated folders signal a boundary leak or missing consolidation.
- Enforce boundary purity: a prompt quote grounds a concept existing, never placing a domain- or modality-specific concept inside a generic contract or layer.
- Keep the promise when changing the implementation: do not require more from callers or provide less than promised, and never weaken checks or tests to make a change pass.

**Coherence and drift checks (integrates with [PostHog Coherence](https://github.com/PostHog/coherence) when available)**
- Catch duplicated definitions (restatements): copied constants, lists, regexes, `===` chains, or parsers that already exist elsewhere in the codebase.
- Catch hand-typed lists: string arrays or mappings re-typed by hand instead of deriving from an existing union, enum, registry, or folder structure.
- Catch retired imports and repeated plumbing motifs: re-introducing old imports or hand-rolling multi-step I/O or glue when a shared wrapper already exists.
- Respect component boundaries, invariants, and chokepoints: no cyclic imports, upward layer crossings, reaching past exposed surfaces, weakening declared invariants, or bypassing an existing security or scoping chokepoint.
- Keep vocabulary consistent: reuse the codebase's established domain terms instead of inventing synonyms.
- Keep tests falsifiable: every test must actually fail if the invariant or promise breaks; flag tautological or mocked-away tests.
- Verify before claiming fixed: never tell the user a bug is fixed or a feature works unless you directly exercised the exact changed runtime path (end-to-end or via a regression test that fails before the fix and passes after without mocking away the broken boundary). When direct verification is not possible, state explicitly what was verified and what was not verified.
- Eliminate timing hacks, redundant serialization where native objects already cross the boundary, repeated `<any>` noise, and unsound `as` casts that fabricate missing fields.

## Workflow

Run the bundled helper script [scripts/anti-slop.py](./scripts/anti-slop.py) from this skill's directory (referred to below as `<skill-dir>/scripts/anti-slop.py`).

### 1. Capture the literal prompt

At the start of the task, store the user's exact verbatim prompt in plain text with no paraphrasing, trimming, or added context:

```bash
python3 <skill-dir>/scripts/anti-slop.py record <<'EOF'
<exact literal user prompt>
EOF
```

The command prints `session=<id>`, `turn=<n>`, and `path=<file>`. Reuse `<id>` for the rest of the session.

Whenever the user sends a follow-up prompt, reversal, or clarification answer, append their exact literal words to the same session file:

```bash
python3 <skill-dir>/scripts/anti-slop.py record --session <id> <<'EOF'
<exact literal follow-up or answer>
EOF
```

### 2. Run cheap checks, then adversarial review on every patch

If the repository already has fast deterministic checks (such as typecheck or lint), run them first to catch cheap structural drift before spending multi-agent inference.

**Optional PostHog Coherence integration:** When `review` detects a `coherence.config.json` covering the changed files (at the repo root or a touched subdirectory), it automatically:
- runs `coherence spec --check`, `coherence boundaries --check`, and (when `"test"` is configured) `coherence run` if the `coherence` CLI is installed, cleaning up any transient `.coherence/` directory if it did not exist beforehand;
- passes the check results and relevant `*.spec.md` invariants/boundaries into the reviewers so patches are audited against both the literal prompt and declared invariants;
- fails the review (`coherence=FAIL`, exit `2`) if any spec, boundary, or invariant check fails.

When Coherence is not configured or not installed, `review` skips it cleanly with zero setup required.

Then run `review` with `--base <ref>`, `--uncommitted`, or a piped unified diff on stdin. It runs `claude`, `codex`, and `agy` in parallel (configurable via `--reviewers`, with optional `--claude-model <model>` or `ANTI_SLOP_CLAUDE_MODEL`) against the stored literal prompt and the patch, printing a `SUMMARY:` line and exiting `0` only if every reviewer (and Coherence, when present) succeeds with `Verdict: PASS` (`2` on any `FAIL`, `1` on CLI error):

```bash
python3 <skill-dir>/scripts/anti-slop.py review \
  --session <id> --repo <path> --base main
```

Or for uncommitted tracked + untracked changes:

```bash
python3 <skill-dir>/scripts/anti-slop.py review \
  --session <id> --repo <path> --uncommitted
```

You can also pipe a scoped diff directly on stdin (`git diff -- <files> | python3 <skill-dir>/scripts/anti-slop.py review --session <id> --repo <path>`).

### 3. Resolve every finding

Lines that trace directly to a quote in the literal prompt file (and respect layer boundaries) are grounded and left unflagged. Every flagged hunk gets one of three verdicts:

- **DELETE**: No ground truth in the literal prompt. Speculative code, unrequested flags or fallbacks, duplicate paths where an existing collection fits, copied definitions, tautological tests, premature abstractions, or layers that do not earn their place. Remove it.
- **SIMPLIFY**: The intent is grounded in the prompt, but the code adds accidental complexity, boundary leakage, bypassed chokepoints, hand-typed duplicates, retired imports, timing hacks, redundant serialization, or type lies. Rewrite it into boring, straightforward code.
- **CLARIFY**: Not found in the literal prompt, yet keeping it looks genuinely necessary (such as error handling, a boundary guarantee, an existing contract, or unresolved ambiguity). Do not silently keep it and do not silently invent a rule. Before asking the user, analyze the real tradeoffs of each path, actively try to kill the false dichotomy by looking for a third option that lets us have the cake and eat it too, and form a concrete recommendation with your reasoning. Present the question with concise tradeoffs, any third option that dissolves the dilemma, and your recommendation, then record the user's literal answer with `record --session <id>` before implementing it.

If reviewers disagree, inspect the cited lines and the literal prompt file yourself. Keep only what is grounded in the prompt or confirmed by the user.

### 4. Re-review after edits

After applying cuts, simplifications, or clarified changes, re-run `review` on the resulting patch. Stop once every remaining line is grounded in the literal prompt or confirmed by the user and `review` exits `0`.

### 5. Verify before reporting

Before telling the user a change or fix works, verify the exact runtime path that changed (live check, integration test, or a regression test that failed before the fix without mocking away the broken boundary). Never claim a fix works from static reasoning alone. If part of the path cannot be verified directly in the current environment, state clearly what was verified and what was not verified so the user knows what remains an untested hypothesis.
