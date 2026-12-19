"""Read and validate the archived HD quality study."""

import json
from pathlib import Path
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from inputs import db, windows
sys.path.insert(0, str(HERE.parents[1] / "budget"))
from records import original
import analyze

NAMES = ("hd", "fixed", "combined", "fixed_directions")
PILOT_ONLY = ("fixed_satd",)
FIELDS = ("Bytes", "SSE", "YSSE")
CONTROL = json.loads((HERE.parents[1] / "anchor/full/points.json").read_text())
PILOT = json.loads((HERE.parent / "combined/points.json").read_text())
BUDGET = json.loads((HERE.parents[1] / "budget/points.json").read_text())


def variants_for(k):
    return NAMES + PILOT_ONLY if k in PILOT else NAMES


def verify(k, record):
    ref = db[k]
    if record["sha256"] != ref["SHA256"] or record["sha256"] != CONTROL[k]["sha256"]:
        raise ValueError("source drift " + k)
    lengths = record["lengths"]
    if (
        sum(lengths) != ref["Frames"]
        or min(lengths) <= 0
        or max(lengths) > 30
        or len(lengths) != len(original(ref["Frames"]))
    ):
        raise ValueError("invalid schedule " + k)
    variants = record["variants"]
    for v in variants_for(k):
        x = variants[v]
        frames = x["Quality"]
        if len(frames) != ref["Frames"] or any(
            not 0 <= y <= s or abs(sim) > 1000000 for s, y, sim in frames
        ):
            raise ValueError(("bad frame", k, v))
        for i, field in enumerate(("SSE", "YSSE")):
            if sum(f[i] for f in frames) != x[field]:
                raise ValueError(("error mismatch", k, v))

    def same(v, other):
        if any(variants[v][f] != other[f] for f in FIELDS):
            raise ValueError(("reproduction failed", k, v))

    same("hd", CONTROL[k]["variants"]["both"])
    if k in PILOT:
        if (
            any(d[k]["sha256"] != ref["SHA256"] for d in (PILOT, BUDGET))
            or BUDGET[k]["lengths"] != lengths
        ):
            raise ValueError("pilot drift " + k)
        same("combined", PILOT[k]["variants"]["combined"])
    if lengths == original(ref["Frames"]):
        same("combined", variants["fixed"])
        if variants["combined"]["Quality"] != variants["fixed"]["Quality"]:
            raise ValueError("frame drift " + k)


def bank(k, adaptive):
    if not adaptive:
        return db[k]["MPEG"] + CONTROL[k]["hd_mpeg"]
    if k in PILOT:
        return BUDGET[k]["schedule_mpeg"] + PILOT[k]["extra"]["schedule"]
    return []
