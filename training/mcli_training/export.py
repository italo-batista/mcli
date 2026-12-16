"""Build priors.json for every plugin in registry-seed from training/data/workflows."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path

from . import SCHEMA_VERSION
from .normalize import Catalog, read_sessions, to_signatures
from .priors import count

REPO = Path(__file__).resolve().parents[2]
SEED = REPO / "registry-seed" / "plugins"
DATA = REPO / "training" / "data" / "workflows"


def inputs_sha256(files: list[Path]) -> str:
    h = hashlib.sha256()
    for f in sorted(files):
        h.update(f.name.encode())
        h.update(f.read_bytes())
    return h.hexdigest()


def build_plugin(name: str, seed: Path = SEED, data: Path = DATA) -> dict:
    plugin_json = seed / name / "plugin.json"
    cat = Catalog.load(plugin_json)
    corpus = sorted((data / name).glob("*.txt"))
    sequences: list[list[str]] = []
    for f in corpus:
        sequences.extend(to_signatures(cat, read_sessions(f)))
    unigrams, transitions = count(sequences)
    return {
        "schema_version": SCHEMA_VERSION,
        "source": {
            "generator": "training/mcli_training/export.py",
            "inputs_sha256": inputs_sha256([*corpus, plugin_json]),
            "sessions": str(len(sequences)),
        },
        "unigrams": unigrams,
        "transitions": transitions,
    }


def write(name: str, priors: dict, seed: Path = SEED) -> Path:
    out = seed / name / "priors.json"
    out.write_text(json.dumps(priors, indent=2, sort_keys=True) + "\n")
    return out


def build_all(seed: Path = SEED, data: Path = DATA) -> list[Path]:
    written = []
    for d in sorted(p for p in data.iterdir() if p.is_dir()):
        if (seed / d.name / "plugin.json").exists():
            written.append(write(d.name, build_plugin(d.name, seed, data), seed))
    return written
