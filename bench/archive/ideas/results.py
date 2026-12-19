"""Compare encoder changes with the accepted HD build at matched YUV PSNR."""

import argparse
import sys
import csv
from pathlib import Path
from statistics import mean, median
import json
import hashlib

from inputs import HERE, db, pilot, windows, keys, subset
sys.path.insert(0, str(HERE.parent / "budget"))
from records import original
import analyze

NAMES = (
    "hd",
    "directions",
    "biwide",
    "transport",
    "satd",
    "chroma",
    "pan",
    "mvprice",
    "trellis",
    "prior",
    "schedule",
)
PAIRED = ("hd", "combined")
ADAPTIVE = ("schedule", "combined")

old = json.loads((HERE.parent / "budget/points.json").read_text())


def refs(k, mode):
    if old[k]["sha256"] != db[k]["SHA256"] or pilot[k]["sha256"] != db[k]["SHA256"]:
        raise ValueError(k)
    if mode == "schedule":
        return old[k]["schedule_mpeg"]
    return db[k]["MPEG"] + old[k]["hd_mpeg"] + pilot[k]["hd_mpeg"]


def mode(k, name):
    return (
        "schedule"
        if name in ADAPTIVE and old[k]["lengths"] != original(db[k]["Frames"])
        else "hd"
    )


def score(k, r, name, fixed=False):
    if r["sha256"] != db[k]["SHA256"]:
        raise ValueError("source drift " + k)
    x = r["variants"][name]
    if name == "hd" and any(
        x[f] != pilot[k]["variants"]["both"][f] for f in ("Bytes", "SSE", "YSSE")
    ):
        raise ValueError("HD control drift " + k)
    m = "hd" if fixed else mode(k, name)
    bank = refs(k, m) + r["extra"][m]
    for b in (0, 2):
        if not analyze.interpolate([p for p in bank if p["B"] == b], x["SSE"]):
            raise ValueError(("unmatched", k, name, b))
    scored = analyze.score(*windows[k], dict(db[k], Pata=x, MPEG=bank))
    return dict(
        variant=name,
        id=k,
        category=scored["category"],
        height=scored["height"],
        frames=scored["frames"],
        boundaries=m,
        **{
            f: scored[f]
            for f in (
                "pata_bytes",
                "mpeg1_est_bytes",
                "pata_psnr",
                "pata_y_psnr",
                "saving_pct",
                "b",
                "q_low",
                "q_high",
            )
        },
        encode_us=x["CPUus"],
        **({"decode_us": x["DecodeUS"]} if "DecodeUS" in x else {}),
    )


def summarize(rows, control, group):
    def total(r, f):
        return sum(x[f] for x in r)

    def change(f):
        return round(100 * (total(rows, f) / total(control, f) - 1), 4)

    def deltas(f):
        return [x[f] - y[f] for x, y in zip(rows, control, strict=True)]

    drops = [
        analyze.pooled(rows[:i] + rows[i + 1 :])
        - analyze.pooled(control[:i] + control[i + 1 :])
        for i in range(len(rows))
    ]
    return dict(
        variant=rows[0]["variant"],
        group=group,
        clips=len(rows),
        frames=total(rows, "frames"),
        saving_pct=round(analyze.pooled(rows), 6),
        gain_pp=round(analyze.pooled(rows) - analyze.pooled(control), 6),
        improved=sum(x > 0 for x in deltas("saving_pct")),
        median_gain_pp=round(median(deltas("saving_pct")), 5),
        leave_min_pp=round(min(drops), 5),
        leave_max_pp=round(max(drops), 5),
        bytes=total(rows, "pata_bytes"),
        bytes_change_pct=change("pata_bytes"),
        delta_db=round(mean(deltas("pata_psnr")), 5),
        worst_db=round(min(deltas("pata_psnr")), 5),
        delta_y_db=round(mean(deltas("pata_y_psnr")), 5),
        cpu_s=round(total(rows, "encode_us") / 1e6, 4),
        cpu_change_pct=change("encode_us"),
        **(
            dict(
                decode_cpu_s=round(total(rows, "decode_us") / 1e6, 4),
                decode_change_pct=change("decode_us"),
            )
            if "decode_us" in rows[0]
            else {}
        ),
    )


def groups():
    yield "all", keys
    yield "second", subset(1)
    yield "first", subset(0)
    for h in [720, 1080]:
        yield str(h), [k for k in keys if db[k]["Height"] == h]
    with (HERE.parents[1] / "ugc/audit.csv").open() as f:
        motion = {x["id"]: float(x["motion"]) for x in csv.DictReader(f)}
    yield "highest_motion", sorted(keys, key=motion.get)[-12:]
    yield (
        "gaming_sports",
        [k for k in keys if windows[k][0]["category"] in ("Gaming", "Sports")],
    )


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("output", type=Path)
    ap.add_argument("--html", type=Path)
    ap.add_argument(
        "--combined", action="store_true", help="compare 1+2+4 against the HD control"
    )
    args = ap.parse_args()
    names = PAIRED if args.combined else NAMES
    source = HERE / "combined" if args.combined else HERE
    out = args.output
    out.mkdir(exist_ok=True, parents=True)
    data = json.loads((source / "points.json").read_text())
    if set(data) != set(keys):
        raise ValueError("incomplete set")
    scores = {v: {k: score(k, data[k], v) for k in keys} for v in names}
    if args.combined:
        # Hold the MPEG-1 control fixed to separate its response to moved restarts.
        fixed = {k: score(k, data[k], "combined", fixed=True) for k in keys}
        analyze.write(out / "fixed_mpeg.csv", list(fixed.values()))
    summary = []
    for group, selection in groups():
        ctrl = [scores["hd"][k] for k in selection]
        rows = [
            summarize([scores[v][k] for k in selection], ctrl, group) for v in names
        ]
        summary.extend(sorted(rows, key=lambda r: -r["gain_pp"]))
    analyze.write(
        out / "scores.csv", [x for rows in scores.values() for x in rows.values()]
    )
    analyze.write(out / "summary.csv", summary)
    if args.html:
        if args.combined:
            prior = json.loads((HERE / "points.json").read_text())
            singles = ("biwide", "schedule", "mvprice")
            for v in singles:
                scores[v] = {k: score(k, prior[k], v) for k in keys}
            for group, selection in groups():
                control = [score(k, prior[k], "hd") for k in selection]
                for v in singles:
                    summary.append(
                        summarize([scores[v][k] for k in selection], control, group)
                    )
            summary.sort(key=lambda row: -row["gain_pp"])
        template = (HERE / "report.html.in").read_text()
        payload = json.dumps(
            dict(summary=summary, scores=scores, groups=dict(groups())),
            separators=(",", ":"),
        ).replace("<", "\\u003c")
        args.html.parent.mkdir(parents=True, exist_ok=True)
        args.html.write_text(template.replace("__DATA__", payload))


if __name__ == "__main__":
    main()
