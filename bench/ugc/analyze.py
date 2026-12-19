"""Recompute the paired report from raw squared errors. No media required."""

import argparse
import collections
import csv
import json
import math
import pathlib
import random
import statistics

from fetch import ROOT, rows
from plan import plans


def psnr(n, e):
    return 10 * math.log10(65025 * n / e) if e else math.inf


def interpolate(points, target):
    """Interpolate log bytes between adjacent q values within each B mode."""
    candidates = []
    for bf in (0, 2):
        series = sorted((p for p in points if p["B"] == bf), key=lambda p: p["Q"])
        for p in series:
            if p["SSE"] == target:
                candidates.append((float(p["Bytes"]), bf, p["Q"], p["Q"]))
        for a, b in zip(series, series[1:]):
            if a["Q"] + 1 != b["Q"] or not 0 < a["SSE"] < target < b["SSE"]:
                continue
            f = math.log(target / a["SSE"]) / math.log(b["SSE"] / a["SSE"])
            estimate = a["Bytes"] * (b["Bytes"] / a["Bytes"]) ** f
            candidates.append((estimate, bf, a["Q"], b["Q"]))
    return min(candidates) if candidates else None


def read_measurement(path):
    data = json.loads(path.read_text())
    # The measurement binary uses one counter type. The MPEG command-line
    # settings B and Q have no meaning in the Pata counter.
    for field in ("B", "Q"):
        data["Pata"].pop(field, None)
    return data


def score(row, win, result):
    w, h, n = result["Width"], result["Height"], result["Frames"]
    if (w, h, n) != (win["width"], win["height"], win["frames"]):
        raise ValueError("geometry mismatch")
    length = w * h * n * 3 // 2
    pata, refs = result["Pata"], result["MPEG"]
    if {p["B"] for p in refs} != {0, 2}:
        raise ValueError("incomplete MPEG search")
    if len(set((p["B"], p["Q"]) for p in refs)) != len(refs):
        raise ValueError("duplicate q")
    for p in [pata] + refs:
        if p["Bytes"] <= 0 or not 0 <= p["YSSE"] <= p["SSE"] <= 65025 * length:
            raise ValueError("bad measurement")
    db = psnr(length, pata["SSE"])

    def gap(p):
        return 0.0 if p["SSE"] == pata["SSE"] else abs(psnr(length, p["SSE"]) - db)

    near = min(refs, key=lambda p: (gap(p), p["Bytes"]))
    pair = interpolate(refs, pata["SSE"])
    est, b, lo, hi = pair if pair else ("", "", "", "")
    return dict(
        id=row["id"],
        category=row["category"],
        creator=row["creator"],
        width=w,
        height=h,
        first=win["first"],
        frames=n,
        raw_sha256=result["SHA256"],
        pata_bytes=pata["Bytes"],
        pata_psnr=round(db, 5),
        pata_y_psnr=round(psnr(w * h * n, pata["YSSE"]), 5),
        mpeg1_est_bytes=round(est, 3) if pair else "",
        b=b,
        q_low=lo,
        q_high=hi,
        saving_pct=round(100 * (1 - pata["Bytes"] / est), 5) if pair else "",
        nearest_bytes=near["Bytes"],
        nearest_b=near["B"],
        nearest_q=near["Q"],
        nearest_psnr=round(psnr(length, near["SSE"]), 5),
        abs_gap_db=round(gap(near), 5),
    )


def pooled(rr, col="mpeg1_est_bytes"):
    return 100 * (1 - sum(r["pata_bytes"] for r in rr) / sum(r[col] for r in rr))


def stats(name, rr):
    valid = [r for r in rr if r["mpeg1_est_bytes"]]
    if not valid:
        raise ValueError("no brackets: " + name)
    saved = [r["saving_pct"] for r in valid]
    return dict(
        group=name,
        clips=len(rr),
        matched=len(valid),
        wins=sum(x > 0 for x in saved),
        saved40=sum(x >= 40 for x in saved),
        total_pct=round(pooled(valid), 3),
        median_pct=round(statistics.median(saved), 3),
        pata_bytes=sum(r["pata_bytes"] for r in valid),
        mpeg1_est_bytes=round(sum(r["mpeg1_est_bytes"] for r in valid)),
        mean_psnr=round(statistics.mean(r["pata_psnr"] for r in valid), 3),
        nearest_all_pct=round(pooled(rr, "nearest_bytes"), 3),
        nearest_mae_db=round(statistics.mean(r["abs_gap_db"] for r in rr), 4),
    )


def write(path, data):
    with path.open("w", encoding="utf8") as f:
        out = csv.DictWriter(f, data[0], lineterminator="\n")
        out.writeheader()
        out.writerows(data)


def summary(records):
    output = [stats("all", records)]
    for key in ["height", "category"]:
        for k in sorted({r[key] for r in records}):
            output.append(stats(str(k), [r for r in records if r[key] == k]))
    with (ROOT / "audit.csv").open() as f:
        metrics = {r["id"]: r for r in csv.DictReader(f)}
    for metric in ("motion", "detail"):
        ordered = sorted(records, key=lambda r: float(metrics[r["id"]][metric]))
        for i in range(4):
            output.append(
                stats(
                    metric + "_Q" + str(i + 1),
                    ordered[i * len(records) // 4 : (i + 1) * len(records) // 4],
                )
            )
    return output


def sensitivity(records):
    valid = [r for r in records if r["mpeg1_est_bytes"]]
    by = collections.defaultdict(list)
    for r in valid:
        by[r["creator"]].append(r)
    groups = list(by.values())
    rng = random.Random(421)
    samples = sorted(
        pooled([r for group in rng.choices(groups, k=len(groups)) for r in group])
        for _ in range(5000)
    )
    leave = [pooled([r for r in valid if r["creator"] != key]) for key in by]
    print("creator bootstrap 2.5%,97.5%", round(samples[125], 3), round(samples[4874], 3))
    print("leave one creator out", round(min(leave), 3), round(max(leave), 3))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=pathlib.Path)
    parser.add_argument(
        "--from-dir", type=pathlib.Path, help="build a new archive from review.py outputs"
    )
    args = parser.parse_args()
    args.output.mkdir(exist_ok=True, parents=True)
    archive = {}
    if not args.from_dir:
        archive = json.loads((ROOT / "points.json").read_text())
    records = []
    for r, w in zip(rows(), plans(), strict=True):
        if w["split"] != "review" or w["excluded"]:
            continue
        k = r["id"]
        if args.from_dir:
            archive[k] = read_measurement(args.from_dir / (k + ".json"))
        records.append(score(r, w, archive[k]))
    if len(archive) != len(records):
        raise ValueError("unexpected archive entries")
    if args.from_dir:
        (args.output / "points.json").write_text(
            "{\n"
            + ",\n".join(
                json.dumps(k) + ":" + json.dumps(v, separators=(",", ":"))
                for k, v in sorted(archive.items())
            )
            + "\n}\n"
        )
    write(args.output / "scores.csv", records)
    write(args.output / "summary.csv", summary(records))
    sensitivity(records)


if __name__ == "__main__":
    main()
