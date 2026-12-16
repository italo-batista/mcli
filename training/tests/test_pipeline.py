import json
import shlex
from pathlib import Path

from mcli_training.export import SEED, build_plugin
from mcli_training.normalize import Catalog, signature
from mcli_training.priors import count

FIXTURES = Path(__file__).parent / "fixtures"


def test_signature_parity_with_go():
    cases = json.loads((FIXTURES / "signatures.json").read_text())
    cats = {}
    for c in cases:
        cat = cats.setdefault(c["plugin"], Catalog.load(SEED / c["plugin"] / "plugin.json"))
        assert signature(cat, shlex.split(c["line"])) == c["signature"], c["line"]


def test_count_is_deterministic_and_ok_conditioned():
    seqs = [["a", "b", "c"], ["a", "b"]]
    uni, trans = count(seqs)
    assert uni == {"a": 2.0, "b": 2.0, "c": 1.0}
    assert trans == {"a|ok": {"b": 2.0}, "b|ok": {"c": 1.0}}
    assert list(trans) == sorted(trans)


def test_build_plugin_reproducible():
    a = build_plugin("kubectl")
    b = build_plugin("kubectl")
    assert a == b
    assert a["transitions"]["kubectl get pods|ok"]["kubectl logs"] > 0
    assert len(a["source"]["inputs_sha256"]) == 64
