"""Compare the fixed and adaptive motion builds on identical source windows."""

import argparse
import csv
import json
from pathlib import Path
import statistics
import sys

HERE = Path(__file__).resolve().parent
BENCH = HERE.parent
sys.path.insert(0, str(BENCH.parent / "ugc"))
import analyze
import fetch
from plan import plans


def read(name):
    return json.loads((BENCH / name / "points.json").read_text())


def measure(sources, windows, archive, original):
    result = {}
    for key, win in windows.items():
        if key not in archive:
            continue
        v = archive[key]
        if v["SHA256"] != original[key]["SHA256"]:
            raise ValueError("wrong source window " + key)
        for b in (0, 2):
            if not analyze.interpolate([p for p in v["MPEG"] if p["B"] == b], v["Pata"]["SSE"]):
                raise ValueError("missing MPEG-1 bracket " + key)
        result[key] = analyze.score(sources[key], win, v)
    return result


def comparison(name, keys, records):
    a, b = ([records[variant][k] for k in keys] for variant in ("fixed", "split"))
    old, new = analyze.stats(name, a), analyze.stats(name, b)
    return dict(
        group=name,
        clips=len(keys),
        fixed_pct=old["total_pct"],
        split_pct=new["total_pct"],
        gain_pp=round(analyze.pooled(b) - analyze.pooled(a), 3),
        fixed_bytes=old["pata_bytes"],
        split_bytes=new["pata_bytes"],
        byte_reduction_pct=round(100 * (1 - new["pata_bytes"] / old["pata_bytes"]), 3),
        mean_psnr_change=round(
            statistics.mean(y["pata_psnr"] - x["pata_psnr"] for x, y in zip(a, b)), 4
        ),
        matched_improved=sum(y["saving_pct"] > x["saving_pct"] for x, y in zip(a, b)),
        smaller=sum(y["pata_bytes"] < x["pata_bytes"] for x, y in zip(a, b)),
        fixed_wins=old["wins"],
        split_wins=new["wins"],
        fixed_40=old["saved40"],
        split_40=new["saved40"],
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, help="also write the per-clip and summary tables")
    args = parser.parse_args()
    pilot = read("hd")
    original = read("rebuild")
    archives = {"fixed": read("hd/full"), "split": read("partition")}
    sources = {r["id"]: r for r in fetch.rows()}
    windows = {r["id"]: r for r in plans() if r["split"] == "review" and not r["excluded"]}
    focus = {k for k in windows if sources[k]["category"] in ("Gaming", "Sports")}
    if (
        len(windows) != 183
        or len(pilot) != 48
        or set(archives["fixed"]) != set(windows)
        or set(archives["split"]) != focus.union(pilot)
    ):
        raise ValueError("unexpected review selection")
    for k, value in pilot.items():
        if value["hd"] != archives["fixed"][k]["Pata"]:
            raise ValueError("fixed-motion pilot drift " + k)
    records = {
        name: measure(sources, windows, archive, original) for name, archive in archives.items()
    }

    with (BENCH.parent / "ugc/audit.csv").open() as f:
        motion = {r["id"]: float(r["motion"]) for r in csv.DictReader(f)}
    ranked = sorted(pilot, key=motion.get)
    groups = {
        "balanced": list(pilot),
        "720": [k for k in pilot if windows[k]["height"] == 720],
        "1080": [k for k in pilot if windows[k]["height"] == 1080],
        "low_motion": ranked[:12],
        "high_motion": ranked[-12:],
    }
    for c in ("Gaming", "Sports"):
        groups[c] = [k for k in windows if sources[k]["category"] == c]
        groups[c + "_extra"] = [k for k in groups[c] if k not in pilot]
    table = [comparison(name, keys, records) for name, keys in groups.items()]
    if args.output:
        for name, part in records.items():
            dest = args.output / name
            dest.mkdir(parents=True, exist_ok=True)
            analyze.write(dest / "scores.csv", list(part.values()))
            keys = windows if name == "fixed" else pilot
            analyze.write(dest / "summary.csv", analyze.summary([part[k] for k in keys]))
    writer = csv.DictWriter(sys.stdout, fieldnames=list(table[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(table)


if __name__ == "__main__":
    main()
