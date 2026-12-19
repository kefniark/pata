"""Validate the archived review windows and load their measurements."""

import csv
import json
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[2] / "ugc"))
import analyze
from fetch import rows, ROOT
from plan import plans

db = json.loads((ROOT.parent / "archive/hd/full/points.json").read_text())
pilot = json.loads((HERE.parent / "points.json").read_text())
names = ("hd", "both")


def inputs():
    windows = {}
    with (ROOT / "windows.csv").open() as fp:
        for r, w, c in zip(rows(), plans(), csv.DictReader(fp), strict=True):
            if {k: str(v) for k, v in w.items()} != c or r["id"] != w["id"]:
                raise ValueError("window drift")
            if w["split"] == "review" and not w["excluded"]:
                windows[r["id"]] = (r, w)
    if set(windows) != set(db) or not set(pilot) <= set(db):
        raise ValueError("review drift")
    return windows
