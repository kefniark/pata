"""Verify the anchor trials and compare packet costs by picture role."""

import argparse
import csv
import json
import math
from pathlib import Path
import runpy
from types import SimpleNamespace

from study import BUDGET, HERE, VARIANTS, configure, prior, records as archive

import analyze

budget = SimpleNamespace(**runpy.run_path(str(BUDGET / "report.py")))
trace = runpy.run_path(str(BUDGET / "trace/report.py"))


def role_costs(t):
    result = {}
    matrix = t["SyntaxBits"]
    for i, role in enumerate(trace["ROLES"]):
        row = matrix[i]
        result[role] = sum(row) / 8
        result[role + "_coeff"] = sum(row[4:]) / 8
        result[role + "_low_mid"] = (row[5] + row[6]) / 8
        result[role + "_motion"] = row[2] / 8
    result["dependent"] = result["mid"] + result["leaf"]
    result["dependent_coeff"] = result["mid_coeff"] + result["leaf_coeff"]
    result["metadata"] = t["HeaderBytes"] + t["BandBytes"]
    result["ans_residual"] = (
        t["Bytes"] - result["metadata"] - sum(result[r] for r in trace["ROLES"])
    )
    return result


def score(key, item, v):
    shot = archive.reference[key]
    r = budget.score(key, item, v)
    t = item["traces"][v]
    trace["check"](key, t, dict(shot, hd=item["variants"][v]))
    if (
        v in ("local", "wide")
        and t["SyntaxBits"][0] != item["traces"]["hd"]["SyntaxBits"][0]
    ):
        raise ValueError("changed key picture " + key)
    return dict(r, **role_costs(t))


def totals(v, group, keys, records):
    row = budget.summary(v, group, keys, records)

    def total(name, field):
        return sum(records[name][k][field] for k in keys)

    for field in (
        "key",
        "anchor",
        "anchor_coeff",
        "anchor_low_mid",
        "anchor_motion",
        "mid",
        "leaf",
        "dependent",
        "dependent_coeff",
        "metadata",
        "ans_residual",
    ):
        a, b = total("hd", field), total(v, field)
        row[field + "_bytes"] = round(b, 2)
        row[field + "_saved_bytes"] = round(a - b, 2)
        if field not in ("metadata", "ans_residual"):
            row[field + "_reduction_pct"] = round(100 * (1 - b / a), 4) if a else 0
    if not math.isclose(
        sum(
            row[f + "_bytes"]
            for f in ("key", "anchor", "dependent", "metadata", "ans_residual")
        ),
        row["pata_bytes"],
        abs_tol=0.05,
    ):
        raise ValueError("incomplete accounting")
    return row


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument(
        "--html", type=Path, help="also write a self-contained comparison"
    )
    parser.add_argument(
        "--timing",
        type=Path,
        default=HERE / "timing.csv",
        help="first-group CPU measurements to include with --html",
    )
    args = parser.parse_args()
    configure()
    points = json.loads((HERE / "points.json").read_text())
    if len(points) != 48 or points.keys() != archive.chosen.keys():
        raise ValueError("wrong sample")
    records = {
        v: {k: score(k, item, v) for k, item in points.items()} for v in VARIANTS
    }
    with (HERE.parents[1] / "ugc/audit.csv").open() as f:
        motion = {r["id"]: float(r["motion"]) for r in csv.DictReader(f)}
    ordered = sorted(archive.chosen, key=motion.get)
    groups = {"all": list(points)}
    for h in (720, 1080):
        groups[str(h)] = [k for k in points if archive.reference[k]["Height"] == h]
    for i in range(4):
        groups[f"motion_q{i + 1}"] = ordered[12 * i : 12 * (i + 1)]
    for c in sorted({budget.SOURCES[k]["category"] for k in points}):
        groups[c] = [k for k in points if budget.SOURCES[k]["category"] == c]
    rows = [
        totals(v, group, keys, records)
        for group, keys in groups.items()
        for v in VARIANTS
    ]
    args.output.mkdir(exist_ok=True, parents=True)
    analyze.write(args.output / "summary.csv", rows)
    analyze.write(
        args.output / "scores.csv",
        [
            dict(r, motion_quartile=1 + ordered.index(k) // 12)
            for v in VARIANTS
            for k, r in records[v].items()
        ],
    )

    if args.html:

        def read(name):
            with (args.output / name).open() as f:
                return list(csv.DictReader(f))

        with args.timing.open() as f:
            timing = list(csv.DictReader(f))
        if len(timing) != len(points) or {s["id"] for s in timing} != points.keys():
            raise ValueError("timing source mismatch")
        data = dict(
            summary=read("summary.csv"), scores=read("scores.csv"), timing=timing
        )
        contents = json.dumps(data, separators=(",", ":")).replace("<", r"\u003c")
        template = (HERE / "dashboard.html.in").read_text()
        args.html.parent.mkdir(exist_ok=True, parents=True)
        args.html.write_text(template.replace("__DATA__", contents))


if __name__ == "__main__":
    main()
