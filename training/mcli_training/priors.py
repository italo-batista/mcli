"""Deterministic transition and unigram counting over signature sequences."""

from __future__ import annotations

from collections import Counter, defaultdict

EXIT_OK = "ok"


def count(sequences: list[list[str]]) -> tuple[dict[str, float], dict[str, dict[str, float]]]:
    """Return (unigrams, transitions) where transitions keys are "<prev>|ok".

    Public corpora rarely record exit codes, so every transition is attributed to a
    successful previous command (exit class "ok"); error-conditioned behaviour is
    learned locally and from plugin failure rules.
    """
    uni: Counter[str] = Counter()
    trans: dict[str, Counter[str]] = defaultdict(Counter)
    for seq in sequences:
        uni.update(seq)
        for prev, nxt in zip(seq, seq[1:], strict=False):
            trans[f"{prev}|{EXIT_OK}"][nxt] += 1
    unigrams = {k: float(v) for k, v in sorted(uni.items())}
    transitions = {k: {n: float(c) for n, c in sorted(v.items())} for k, v in sorted(trans.items())}
    return unigrams, transitions
