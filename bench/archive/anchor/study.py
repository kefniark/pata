"""Load the archived anchor trial definitions and paired results."""

import json
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "budget"))
import records
sys.path.insert(0, str(records.HERE.parents[1] / "ugc"))

HERE = Path(__file__).resolve().parent
BUDGET = HERE.parent / "budget"
VARIANTS = ["hd", "wide", "local", "prices", "both"]
prior = json.loads((BUDGET / "points.json").read_text())


def configure():
    for k, item in prior.items():
        ref = records.reference[k]
        if ref["SHA256"] != item["sha256"]:
            raise ValueError(k)
        ref["Pata"] = item["variants"]["shortlist"]
        ref["MPEG"] = ref["MPEG"] + item["hd_mpeg"]
