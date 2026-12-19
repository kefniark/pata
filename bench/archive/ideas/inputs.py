"""Load the 48 balanced pilot windows. Retain both halves in the original SHA-256 order."""

import hashlib
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "anchor/full"))
from windows import pilot, db, inputs

windows = inputs()
buckets = {}
for k in sorted(pilot, key=lambda k: hashlib.sha256(k.encode()).digest()):
    row, w = windows[k]
    buckets.setdefault((row["category"], w["height"]), []).append(k)
if len(buckets) != 24 or any(len(v) != 2 for v in buckets.values()):
    raise ValueError("pilot selection drift")


def subset(index):
    return sorted(
        [pair[index] for pair in buckets.values()],
        key=lambda k: -db[k]["Pata"]["CPUus"],
    )


keys = subset(1) + subset(0)

