"""Map command lines to signatures exactly like internal/plugin/catalog (Go).

A signature is the binary, the matched (sub)command path and, when the command
declares ``signature_arg``, the canonical value of that positional argument,
e.g. ``kubectl get pods`` or ``docker logs``.
"""

from __future__ import annotations

import json
import shlex
from dataclasses import dataclass
from pathlib import Path


@dataclass
class Catalog:
    binary: str
    commands: list[dict]
    global_flags: list[dict]

    @classmethod
    def load(cls, plugin_json: Path) -> Catalog:
        data = json.loads(plugin_json.read_text())
        cat = data["catalog"]
        return cls(binary=data["binary"], commands=cat["commands"], global_flags=cat.get("global_flags", []))


def _find_sub(node: dict, word: str) -> dict | None:
    for sub in node.get("subcommands", []):
        if sub["name"] == word or word in sub.get("aliases", []):
            return sub
    return None


def _find_flag(chain: list[dict], global_flags: list[dict], name: str) -> dict | None:
    for node in reversed(chain):
        for f in node.get("flags", []):
            if f["name"] == name or (f.get("short") and f["short"] == name):
                return f
    for f in global_flags:
        if f["name"] == name or (f.get("short") and f["short"] == name):
            return f
    return None


def _arg_at(node: dict, i: int) -> dict | None:
    args = node.get("args", [])
    if not args:
        return None
    if i < len(args):
        return args[i]
    if args[-1].get("repeatable"):
        return args[-1]
    return None


def signature(cat: Catalog, argv: list[str]) -> str:
    """Return the signature of argv (argv[0] is the binary)."""
    root = {"name": cat.binary, "subcommands": cat.commands}
    node, chain, path, positionals = root, [root], [], []
    pending = False
    after_dashes = False
    for tok in argv[1:]:
        if pending:
            pending = False
            continue
        if after_dashes:
            positionals.append(tok)
            continue
        if tok == "--":
            after_dashes = True
            continue
        if tok.startswith("-") and len(tok) > 1:
            name, has_val = tok.split("=", 1)[0], "=" in tok
            f = _find_flag(chain, cat.global_flags, name)
            if f is None and not name.startswith("--") and len(name) > 2:
                last = _find_flag(chain, cat.global_flags, "-" + name[-1])
                if last is not None and last.get("takes_value") and not has_val:
                    pending = True
                continue
            if not has_val and f is not None and f.get("takes_value"):
                pending = True
            continue
        if not positionals:
            sub = _find_sub(node, tok)
            if sub is not None:
                node = sub
                chain.append(sub)
                path.append(sub["name"])
                continue
        positionals.append(tok)
    parts = [cat.binary, *path]
    idx = node.get("signature_arg")
    if idx is not None and idx < len(positionals):
        arg = _arg_at(node, idx) or {}
        value = positionals[idx]
        parts.append(arg.get("canonical", {}).get(value, value))
    return " ".join(parts)


def read_sessions(path: Path) -> list[list[str]]:
    """Read a corpus: blank lines separate sessions, '#' lines are comments."""
    sessions: list[list[str]] = []
    cur: list[str] = []
    for raw in path.read_text().splitlines():
        line = raw.strip()
        if line.startswith("#"):
            continue
        if not line:
            if cur:
                sessions.append(cur)
                cur = []
            continue
        cur.append(line)
    if cur:
        sessions.append(cur)
    return sessions


def to_signatures(cat: Catalog, sessions: list[list[str]]) -> list[list[str]]:
    out = []
    for s in sessions:
        sigs = []
        for line in s:
            argv = shlex.split(line)
            if argv and argv[0] == cat.binary:
                sigs.append(signature(cat, argv))
        if sigs:
            out.append(sigs)
    return out
