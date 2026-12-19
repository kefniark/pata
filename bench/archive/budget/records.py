"""Archived encoder trials used by the budget reports."""

import json
from pathlib import Path
HERE = Path(__file__).resolve().parent
VARIANTS = [
    "hd",
    "no-refine",
    "basic-search",
    "static",
    "greedy",
    "trace",
    "temporal",
    "statistical",
    "schedule",
    "shortlist",
    "balanced",
]

reference = json.loads((HERE.parent / "hd/full/points.json").read_text())
chosen = json.loads((HERE.parent / "hd/points.json").read_text())


def original(n):
    return [min(n - start, 30) for start in range(0, n, 30)]
