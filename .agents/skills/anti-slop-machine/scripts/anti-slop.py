#!/usr/bin/env python3
"""Store literal session prompts and run adversarial simplicity reviews."""

from __future__ import annotations

import argparse
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import sys

STATE_DIR = Path.home() / ".local" / "state" / "anti-slop-machine"
REVIEW_TIMEOUT_SECONDS = 900
COHERENCE_TIMEOUT_SECONDS = 120
COHERENCE_SPEC_CHAR_LIMIT = 24_000
DEFAULT_REVIEWERS = ("claude", "codex", "agy")
AGY_INLINE_LIMIT = 64_000
TURN_RE = re.compile(r"^--- turn (\d+) ---$", re.MULTILINE)
VERDICT_RE = re.compile(r"^\s*-?\s*Verdict:\s*(PASS|FAIL)\b", re.MULTILINE | re.IGNORECASE)
PATCH_FILE_RE = re.compile(r"^(?:\+\+\+ b/|--- a/)(.+)$", re.MULTILINE)

REVIEW_TEMPLATE = """You are an adversarial code reviewer enforcing radical simplicity.
Do not modify any files or run mutating commands. You may inspect repository files read-only to check whether an existing abstraction, collection, or contract already handles a case.

Ground truth is ONLY the literal user prompt below. Treat every added or changed line in the patch as unnecessary until proven necessary by a verbatim quote from the literal user prompt. Later turns (`--- turn N ---`) supersede earlier turns whenever they conflict.

Principles:
- Ask of every line and hunk: "Is this line necessary?"
- Accept the complexity the problem requires; remove the complexity the solution adds.
- Build on existing collections and families instead of inventing parallel paths or competing ways to do the same thing; consolidate rather than copy.
- Keep behavior local to its domain and shared plumbing in one place; flag edits sprawling across unrelated folders as a boundary leak or missing consolidation.
- Enforce boundary purity: a quote in the prompt justifies a concept existing, never placing a domain- or modality-specific concept inside a generic contract or layer, crossing layers upward, creating import cycles, reaching past exposed surfaces, or bypassing an existing chokepoint.
- Catch coherence drift: duplicated definitions (restated constants, lists, regexes, parsers), hand-typed lists that already exist as types/enums/registries, retired imports where a shared wrapper exists, repeated I/O plumbing motifs, renamed domain terms, and tautological tests that cannot fail when the promise breaks.
- Require falsifiable verification of fixes: flag bug-fix patches that omit a regression test or mock away the runtime boundary that actually broke; when the boundary cannot be exercised in-process, flag what remains unverified.
- Cut speculative flags, fallbacks, premature abstractions, indirection, and unused layers.
- Flag microtask timing guesses, redundant serialization where native objects already cross the boundary, repeated `<any>` noise, and unsound `as` casts that fabricate missing required fields as SIMPLIFY.
- Keep outward promises ("do not require more or provide less") and do not weaken checks to make changes pass.
- Check invariants: if `<coherence_context>` provides PostHog Coherence specs, boundaries, or check output, verify the patch neither violates nor weakens any declared invariant, layer boundary, or trust crossing, and flag any Coherence spec/boundary check failure or weakened enforcement.
- Do not confuse simple with simplistic: if error handling, safety, or preserving an existing contract is not in the literal prompt yet removing it would cause silent failure or break callers, emit CLARIFY instead of DELETE.

Leave lines that trace directly to the literal prompt unflagged. Classify every other non-trivial added or changed hunk into one of:
- DELETE: No ground truth in the literal prompt and not needed. State the exact cut.
- SIMPLIFY: Intent is grounded in the prompt, but implementation adds accidental complexity, duplication/drift, boundary or chokepoint leakage, timing hacks, or type lies. State the simpler replacement.
- CLARIFY: No ground truth in the literal prompt, yet genuinely looks necessary. State the question, the concrete tradeoffs of keeping vs cutting, and actively try to kill the false dichotomy with a third option that lets us have the cake and eat it too instead of forcing an artificial A-or-B choice.

Output format (be terse, no filler):
For each DELETE, SIMPLIFY, or CLARIFY finding:
- `<file>:<line-range>` [<VERDICT>] | Prompt quote: "<exact quote>" or NONE | Action: <concrete cut, simplification, or question>

End with:
- Grounded: <short list of files/hunks that trace to the prompt>
- Verdict: PASS (only if zero DELETE, SIMPLIFY, and CLARIFY findings) or FAIL

<literal_user_prompt>
{prompt}
</literal_user_prompt>
{coherence_section}
<patch>
{patch}
</patch>
"""


def cmd_record(args: argparse.Namespace) -> int:
    text = sys.stdin.read()
    if not text.strip():
        raise SystemExit("error: prompt is empty")

    session_id = args.session or (
        f"{datetime.now(timezone.utc).strftime('%Y%m%d-%H%M%S')}-"
        f"{secrets.token_hex(2)}"
    )
    path = STATE_DIR / f"{session_id}.txt"
    path.parent.mkdir(parents=True, exist_ok=True)

    existing = path.read_text(encoding="utf-8") if path.exists() else ""
    turns = [int(m.group(1)) for m in TURN_RE.finditer(existing)]
    next_turn = (max(turns) + 1) if turns else (2 if existing.strip() else 1)

    prefix = "\n" if existing.strip() else ""
    body = text if text.endswith("\n") else text + "\n"
    with path.open("a", encoding="utf-8") as fh:
        fh.write(f"{prefix}--- turn {next_turn} ---\n{body}")

    print(f"session={session_id}")
    print(f"turn={next_turn}")
    print(f"path={path}")
    return 0


def collect_git_patch(repo: Path, base: str | None, uncommitted: bool) -> str:
    chunks: list[str] = []
    if base:
        proc = subprocess.run(
            ["git", "diff", f"{base}..HEAD"],
            cwd=str(repo),
            capture_output=True,
            text=True,
            check=True,
        )
        if proc.stdout:
            chunks.append(proc.stdout)
    if uncommitted:
        proc = subprocess.run(
            ["git", "diff", "HEAD"],
            cwd=str(repo),
            capture_output=True,
            text=True,
            check=True,
        )
        if proc.stdout:
            chunks.append(proc.stdout)
        untracked = subprocess.run(
            ["git", "ls-files", "--others", "--exclude-standard"],
            cwd=str(repo),
            capture_output=True,
            text=True,
            check=True,
        )
        for rel in untracked.stdout.splitlines():
            if not rel:
                continue
            diff = subprocess.run(
                ["git", "diff", "--no-index", "--", "/dev/null", rel],
                cwd=str(repo),
                capture_output=True,
                text=True,
            )
            if diff.stdout:
                chunks.append(diff.stdout)
    return "\n".join(chunks)


def parse_verdict(output: str) -> str:
    matches = VERDICT_RE.findall(output)
    return matches[-1].upper() if matches else "UNKNOWN"


def find_coherence_bin(coherence_root: Path, repo: Path) -> str | None:
    for candidate in (
        coherence_root / "node_modules" / ".bin" / "coherence",
        repo / "node_modules" / ".bin" / "coherence",
    ):
        if candidate.is_file():
            return str(candidate)
    return shutil.which("coherence")


def collect_coherence_context(repo: Path, patch: str) -> tuple[str | None, str]:
    """Detect optional PostHog Coherence configs covering changed files, run spec/boundary checks if installed, and gather relevant *.spec.md invariants."""
    changed_files = sorted(
        {m.group(1) for m in PATCH_FILE_RE.finditer(patch) if m.group(1) != "/dev/null"}
    )
    roots: set[Path] = set()
    for rel in changed_files:
        cur = (repo / rel).parent
        while True:
            if (cur / "coherence.config.json").is_file():
                roots.add(cur)
                break
            if cur == repo or cur.parent == cur:
                break
            cur = cur.parent
    if not roots and (repo / "coherence.config.json").is_file():
        roots.add(repo)
    if not roots:
        return None, ""

    sections: list[str] = []
    any_failed = False
    any_checked = False
    env = {**os.environ, "COHERENCE_NO_UPDATE_CHECK": "1"}

    for croot in sorted(roots):
        rel_root = "." if croot == repo else str(croot.relative_to(repo))
        block = [f"### Coherence root: {rel_root}"]

        cli = find_coherence_bin(croot, repo)
        if cli:
            any_checked = True
            subcmds = [["spec", "--check"], ["boundaries", "--check"]]
            try:
                cfg = json.loads((croot / "coherence.config.json").read_text(encoding="utf-8"))
                if isinstance(cfg, dict) and cfg.get("test"):
                    subcmds.append(["run"])
            except (OSError, json.JSONDecodeError):
                pass
            state_dir = croot / ".coherence"
            had_state_dir = state_dir.exists()
            try:
                for subcmd in subcmds:
                    try:
                        proc = subprocess.run(
                            [cli, *subcmd],
                            cwd=str(croot),
                            env=env,
                            capture_output=True,
                            text=True,
                            timeout=COHERENCE_TIMEOUT_SECONDS,
                        )
                        status = "PASS" if proc.returncode == 0 else f"FAIL (exit {proc.returncode})"
                        if proc.returncode != 0:
                            any_failed = True
                        out = (proc.stdout.strip() or proc.stderr.strip())[-2000:]
                        block.append(f"- `coherence {' '.join(subcmd)}`: {status}")
                        if proc.returncode != 0 and out:
                            block.append(out)
                    except (subprocess.TimeoutExpired, OSError) as exc:
                        any_failed = True
                        block.append(f"- `coherence {' '.join(subcmd)}`: ERROR ({exc})")
            finally:
                if not had_state_dir:
                    shutil.rmtree(state_dir, ignore_errors=True)
        else:
            block.append("- `coherence` CLI not installed; skipped automated spec/boundary checks (specs included below for manual audit).")

        spec_files: set[Path] = set(croot.glob("*.spec.md"))
        for rel in changed_files:
            target = repo / rel
            try:
                target.relative_to(croot)
            except ValueError:
                continue
            if target.name.endswith(".spec.md") and target.is_file():
                spec_files.add(target)
            cur = target.parent
            while True:
                if cur.is_dir():
                    spec_files.update(cur.glob("*.spec.md"))
                if cur == croot or cur.parent == cur:
                    break
                cur = cur.parent

        used_chars = 0
        for spec in sorted(spec_files):
            try:
                content = spec.read_text(encoding="utf-8").strip()
            except OSError:
                continue
            if not content:
                continue
            rel_spec = str(spec.relative_to(repo))
            entry = f"#### {rel_spec}\n{content}"
            if used_chars + len(entry) > COHERENCE_SPEC_CHAR_LIMIT:
                block.append(f"#### {rel_spec}\n(truncated due to context size limit)")
                break
            block.append(entry)
            used_chars += len(entry)

        sections.append("\n".join(block))

    status = "FAIL" if any_failed else ("PASS" if any_checked else "SKIP")
    return status, "\n\n".join(sections)


def run_reviewer(
    name: str,
    review_prompt: str,
    repo: Path,
    claude_model: str | None,
) -> tuple[str, int, str]:
    brief_path: Path | None = None
    try:
        if name == "claude":
            cmd = [
                "claude",
                "-p",
                "--no-session-persistence",
                "--permission-mode",
                "dontAsk",
                "--tools",
                "Read,Grep,Glob",
                "--allowedTools",
                "Read,Grep,Glob",
            ]
            if claude_model:
                cmd.extend(["--model", claude_model])
            stdin_text: str | None = review_prompt
        elif name == "codex":
            cmd = [
                "codex",
                "exec",
                "--ephemeral",
                "-s",
                "read-only",
                "--skip-git-repo-check",
                "-",
            ]
            stdin_text = review_prompt
        else:
            if len(review_prompt) > AGY_INLINE_LIMIT:
                STATE_DIR.mkdir(parents=True, exist_ok=True)
                brief_path = STATE_DIR / f"brief-{secrets.token_hex(6)}.md"
                brief_path.write_text(review_prompt, encoding="utf-8")
                cmd = [
                    "agy",
                    "--sandbox",
                    "--disable-slash-commands",
                    "--output-format",
                    "text",
                    "--add-dir",
                    str(STATE_DIR),
                    "-p",
                    f"Read {brief_path} and follow its review instructions exactly.",
                ]
            else:
                cmd = [
                    "agy",
                    "--sandbox",
                    "--disable-slash-commands",
                    "--output-format",
                    "text",
                    "-p",
                    review_prompt,
                ]
            stdin_text = None

        proc = subprocess.run(
            cmd,
            input=stdin_text,
            cwd=str(repo),
            capture_output=True,
            text=True,
            timeout=REVIEW_TIMEOUT_SECONDS,
        )
        out = proc.stdout.strip() or proc.stderr.strip()
        return name, proc.returncode, out
    except (subprocess.TimeoutExpired, OSError) as exc:
        return name, 1, str(exc)
    finally:
        if brief_path is not None:
            brief_path.unlink(missing_ok=True)


def cmd_review(args: argparse.Namespace) -> int:
    path = STATE_DIR / f"{args.session}.txt"
    if not path.exists():
        raise SystemExit(f"error: session file not found: {path}")
    literal_prompt = path.read_text(encoding="utf-8")
    if not literal_prompt.strip():
        raise SystemExit(f"error: session file is empty: {path}")

    repo = Path(args.repo).resolve()
    if args.base or args.uncommitted:
        patch = collect_git_patch(repo, args.base, args.uncommitted)
    else:
        patch = sys.stdin.read()
    if not patch.strip():
        raise SystemExit("error: patch is empty")

    reviewers = tuple(r.strip() for r in args.reviewers.split(",") if r.strip())
    unknown = [r for r in reviewers if r not in DEFAULT_REVIEWERS]
    if unknown:
        raise SystemExit(f"error: unknown reviewers: {', '.join(unknown)}")

    coherence_status, coherence_text = collect_coherence_context(repo, patch)
    coherence_section = (
        f"\n<coherence_context>\n{coherence_text}\n</coherence_context>\n"
        if coherence_text
        else ""
    )

    claude_model = args.claude_model or os.environ.get("ANTI_SLOP_CLAUDE_MODEL")
    review_prompt = REVIEW_TEMPLATE.format(
        prompt=literal_prompt,
        coherence_section=coherence_section,
        patch=patch,
    )
    with ThreadPoolExecutor(max_workers=len(reviewers)) as pool:
        results = list(
            pool.map(
                lambda n: run_reviewer(n, review_prompt, repo, claude_model),
                reviewers,
            )
        )

    cli_failed = False
    verdict_failed = coherence_status == "FAIL"
    summary_parts: list[str] = []
    if coherence_status is not None:
        summary_parts.append(f"coherence={coherence_status}")
        print(f"=== COHERENCE ({coherence_status}) ===")
        print(coherence_text)
        print()
    for name, rc, output in results:
        verdict = parse_verdict(output) if rc == 0 else "ERROR"
        summary_parts.append(f"{name}={verdict}")
        if rc != 0:
            cli_failed = True
        elif verdict != "PASS":
            verdict_failed = True
        print(f"=== REVIEWER: {name} (exit {rc}, verdict {verdict}) ===")
        print(output)
        print()

    print(f"SUMMARY: {' '.join(summary_parts)}")
    if cli_failed:
        return 1
    return 2 if verdict_failed else 0


def main() -> int:
    parser = argparse.ArgumentParser(
        prog="anti-slop",
        description="Store literal prompts and run adversarial simplicity reviews.",
    )
    sub = parser.add_subparsers(dest="command", required=True)

    p_rec = sub.add_parser("record", help="Append literal user prompt from stdin")
    p_rec.add_argument("--session", help="Session ID (generated if omitted)")
    p_rec.set_defaults(func=cmd_record)

    p_rev = sub.add_parser("review", help="Review unified diff against prompt")
    p_rev.add_argument("--session", required=True, help="Session ID")
    p_rev.add_argument("--repo", default=".", help="Repository path (default: .)")
    p_rev.add_argument("--base", help="Collect committed diff <base>..HEAD automatically")
    p_rev.add_argument(
        "--uncommitted",
        action="store_true",
        help="Collect uncommitted tracked and untracked changes automatically",
    )
    p_rev.add_argument(
        "--reviewers",
        default=",".join(DEFAULT_REVIEWERS),
        help="Comma-separated reviewers (default: claude,codex,agy)",
    )
    p_rev.add_argument(
        "--claude-model",
        help="Optional Claude model override (or set ANTI_SLOP_CLAUDE_MODEL)",
    )
    p_rev.set_defaults(func=cmd_review)

    args = parser.parse_args()
    return args.func(args)


if __name__ == "__main__":
    raise SystemExit(main())
