"""CLI: python -m mcli_training build"""

from __future__ import annotations

import sys

from .export import build_all


def main(argv: list[str]) -> int:
    if argv[1:] != ["build"]:
        print("usage: python -m mcli_training build", file=sys.stderr)
        return 2
    for p in build_all():
        print(f"wrote {p}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
