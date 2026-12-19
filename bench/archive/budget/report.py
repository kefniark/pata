"""Recompute the HD experiments and byte breakdown without downloading any video."""

import argparse
import csv
import json
from pathlib import Path
import statistics
import subprocess
import sys

from records import HERE, VARIANTS, chosen, original, reference

sys.path.insert(0, str(HERE.parents[1] / "ugc"))
import analyze
import fetch
from plan import plans

NAMES = [v for v in VARIANTS if v != "trace"] + ["schedule-paired"]
SOURCES = {s["id"]: s for s in fetch.rows()}
WINDOWS = {w["id"]: w for w in plans() if w["split"] == "review" and not w["excluded"]}


def score(key, record, name):
    base = reference[key]
    if record["sha256"] != base["SHA256"] or record["sha256"] != chosen[key]["SHA256"]:
        raise ValueError("source drift " + key)
    point = record["variants"][name.removesuffix("-paired")]
    if name == "hd" and any(
        point[f] != base["Pata"][f] for f in ("SSE", "YSSE", "Bytes")
    ):
        raise ValueError("HD control drift " + key)
    lengths = original(base["Frames"])
    refs = base["MPEG"] + record["hd_mpeg"]
    if name.startswith("schedule"):
        new = record["lengths"]
        if (
            len(new) != len(lengths)
            or sum(new) != base["Frames"]
            or not all(1 <= n <= 30 for n in new)
        ):
            raise ValueError("invalid group schedule " + key)
        if new != lengths and name == "schedule-paired":
            refs = record["schedule_mpeg"]
        if new == lengths and any(
            point[f] != base["Pata"][f] for f in ("Bytes", "SSE", "YSSE")
        ):
            raise ValueError("unexpected change on unchanged schedule " + key)
        lengths = new
    for b in [0, 2]:
        if not analyze.interpolate([r for r in refs if r["B"] == b], point["SSE"]):
            raise ValueError(f"no q bracket for {key} {name} b={b}")
    row = analyze.score(SOURCES[key], WINDOWS[key], dict(base, Pata=point, MPEG=refs))
    return dict(
        variant=name,
        id=key,
        category=row["category"],
        height=row["height"],
        frames=row["frames"],
        lengths="-".join(map(str, lengths)),
        pata_bytes=row["pata_bytes"],
        mpeg1_est_bytes=row["mpeg1_est_bytes"],
        b=row["b"],
        q_low=row["q_low"],
        q_high=row["q_high"],
        saving_pct=row["saving_pct"],
        pata_psnr=row["pata_psnr"],
        pata_y_psnr=row["pata_y_psnr"],
        encode_us=point["CPUus"],
        decode_us=point["DecodeUS"],
    )


def summary(name, group, keys, records):
    rows = [records[name][k] for k in keys]
    ctrl = [records["hd"][k] for k in keys]

    def total(data, field):
        return sum(r[field] for r in data)

    def reduction(field):
        return round(100 * (1 - total(rows, field) / total(ctrl, field)), 3)

    def change(field):
        return round(
            statistics.mean(b[field] - a[field] for a, b in zip(ctrl, rows)), 5
        )

    gain = analyze.pooled(rows) - analyze.pooled(ctrl)
    drops = (
        [
            analyze.pooled(rows[:i] + rows[i + 1 :])
            - analyze.pooled(ctrl[:i] + ctrl[i + 1 :])
            for i in range(len(rows))
        ]
        if len(rows) > 1
        else [gain]
    )
    return dict(
        variant=name,
        group=group,
        clips=len(keys),
        frames=total(rows, "frames"),
        saving_pct=round(analyze.pooled(rows), 6),
        gain_pp=round(gain, 6),
        min_leave_one_out_pp=round(min(drops), 3),
        max_leave_one_out_pp=round(max(drops), 3),
        median_pct=round(statistics.median(r["saving_pct"] for r in rows), 3),
        wins=sum(r["saving_pct"] > 0 for r in rows),
        saved25=sum(r["saving_pct"] >= 25 for r in rows),
        saved30=sum(r["saving_pct"] >= 30 for r in rows),
        improved=sum(b["saving_pct"] > a["saving_pct"] for a, b in zip(ctrl, rows)),
        pata_bytes=total(rows, "pata_bytes"),
        mpeg1_est_bytes=round(total(rows, "mpeg1_est_bytes")),
        file_reduction_pct=reduction("pata_bytes"),
        psnr_db=round(statistics.mean(r["pata_psnr"] for r in rows), 4),
        delta_db=change("pata_psnr"),
        delta_y_db=change("pata_y_psnr"),
        encode_cpu_s=round(total(rows, "encode_us") / 1e6, 3),
        encode_reduction_pct=reduction("encode_us"),
        median_encode_reduction_pct=round(
            statistics.median(
                100 * (1 - b["encode_us"] / a["encode_us"]) for a, b in zip(ctrl, rows)
            ),
            3,
        ),
        less_encode_cpu=sum(
            b["encode_us"] < a["encode_us"] for a, b in zip(ctrl, rows)
        ),
        less_cpu_and_better_saving=sum(
            b["encode_us"] < a["encode_us"] and b["saving_pct"] > a["saving_pct"]
            for a, b in zip(ctrl, rows)
        ),
        smaller_and_higher_psnr=sum(
            b["pata_bytes"] < a["pata_bytes"] and b["pata_psnr"] > a["pata_psnr"]
            for a, b in zip(ctrl, rows)
        ),
        decode_cpu_ms_frame=round(
            total(rows, "decode_us") / total(rows, "frames") / 1000, 4
        ),
    )


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--output", type=Path, required=True)
    ap.add_argument("--points", type=Path, default=HERE / "points.json")
    args = ap.parse_args()
    data = json.loads(args.points.read_text())
    if len(chosen) != 48 or set(data) != set(chosen):
        raise ValueError("expected the balanced 48")
    records = {name: {k: score(k, v, name) for k, v in data.items()} for name in NAMES}
    with (HERE.parents[1] / "ugc/audit.csv").open() as f:
        motion = {r["id"]: float(r["motion"]) for r in csv.DictReader(f)}
    ranked = sorted(chosen, key=motion.get)
    groups = {"all": list(chosen)}
    for height in (720, 1080):
        groups[str(height)] = [k for k in chosen if reference[k]["Height"] == height]
    for i in range(4):
        groups[f"motion_q{i + 1}"] = ranked[i * 12 : (i + 1) * 12]
    for cat in sorted({SOURCES[k]["category"] for k in chosen}):
        groups[cat] = [k for k in chosen if SOURCES[k]["category"] == cat]
    args.output.mkdir(exist_ok=True, parents=True)
    totals = [summary(n, g, keys, records) for g, keys in groups.items() for n in NAMES]
    analyze.write(args.output / "summary.csv", totals)
    analyze.write(
        args.output / "scores.csv",
        [
            dict(r, motion_quartile=1 + ranked.index(k) // 12)
            for n in NAMES
            for k, r in records[n].items()
        ],
    )
    subprocess.run(
        [
            sys.executable,
            HERE / "trace/report.py",
            "--output",
            args.output,
            "--points",
            args.points,
        ],
        check=True,
    )


if __name__ == "__main__":
    main()
