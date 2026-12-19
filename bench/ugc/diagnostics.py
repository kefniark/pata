"""Secondary checks, including the raw/H.264 comparison at common cadence."""

import argparse
import collections
import csv
import json
import pathlib
import statistics

from analyze import interpolate, pooled, read_measurement, score, stats, write
from control import selected
from fetch import ROOT, rows
from plan import plans


def historical(old, points):
    # The archived sweep kept dB values. Error normalized by the Pata
    # squared error gives a unit target and the same interpolation weights.
    result = []
    for r in old:
        target = float(r["research_db"])
        refs = [
            dict(
                B=int(p["b"]),
                Q=int(p["q"]),
                Bytes=int(p["bytes"]),
                SSE=10 ** ((target - float(p["psnr"])) / 10),
            )
            for p in points
            if p["id"] == r["id"]
        ]
        if not any(p["Bytes"] == int(r["mpeg1_bytes"]) for p in refs):
            raise ValueError("missing original MPEG output")
        pair = interpolate(refs, 1)
        if not pair:
            raise ValueError("historical bracket " + r["id"])
        result.append(
            dict(id=r["id"], pata_bytes=int(r["research_bytes"]), mpeg1_est_bytes=pair[0])
        )
    return result


def diagnostics(out, raw_dir=None):
    def read(file):
        with (ROOT / file).open(encoding="utf8") as f:
            return list(csv.DictReader(f))

    data = json.loads((ROOT / "points.json").read_text())
    manifest = {r["id"]: r for r in rows()}
    headers = {r["id"]: r for r in read("raw-headers.csv")}
    metrics = {r["id"]: r for r in read("audit.csv")}
    windows = {w["id"]: w for w in plans()}
    records = {k: score(manifest[k], windows[k], v) for k, v in data.items()}
    raw = json.loads((ROOT / "control.json").read_text()) if raw_dir is None else {}
    controls = {}
    for w, r in selected():
        k = r["id"]
        if raw_dir is not None:
            raw[k] = read_measurement(raw_dir / (k + ".json"))
        controls[k] = score(manifest[k], w, raw[k])
    if set(raw) != set(controls):
        raise ValueError("invalid control IDs")
    if raw_dir is not None:
        (out / "control.json").write_text(
            "{\n"
            + ",\n".join(
                json.dumps(k) + ":" + json.dumps(v, separators=(",", ":"))
                for k, v in sorted(raw.items())
            )
            + "\n}\n"
        )
    write(out / "control.csv", list(controls.values()))
    matched = [
        k for k, c in controls.items() if c["mpeg1_est_bytes"] and records[k]["mpeg1_est_bytes"]
    ]
    groups = [
        stats("raw_30", list(controls.values())),
        stats("h264_30", [records[k] for k in controls]),
        stats("raw_common", [controls[k] for k in matched]),
        stats("h264_common", [records[k] for k in matched]),
    ]
    for name, test in [
        ("raw_fps_below_29", lambda k: float(headers[k]["fps"]) < 29),
        ("raw_fps_near_30", lambda k: 29 <= float(headers[k]["fps"]) <= 31),
        ("raw_fps_above_31", lambda k: float(headers[k]["fps"]) > 31),
        ("nonstandard_geometry", lambda k: windows[k]["width"] not in (1280, 1920)),
        (
            "gaming_720",
            lambda k: manifest[k]["category"] == "Gaming" and windows[k]["height"] == 720,
        ),
        (
            "gaming_1080",
            lambda k: manifest[k]["category"] == "Gaming" and windows[k]["height"] == 1080,
        ),
        (
            "animation_720",
            lambda k: manifest[k]["category"] == "Animation" and windows[k]["height"] == 720,
        ),
        (
            "animation_1080",
            lambda k: manifest[k]["category"] == "Animation" and windows[k]["height"] == 1080,
        ),
        ("no_thumb_repeats", lambda k: int(metrics[k]["repeats"]) == 0),
        (
            "many_thumb_repeats",
            lambda k: int(metrics[k]["repeats"]) >= 0.2 * (int(metrics[k]["frames"]) - 1),
        ),
        ("nearest_within_0.25dB", lambda k: records[k]["abs_gap_db"] <= 0.25),
    ]:
        groups.append(stats(name, [r for k, r in records.items() if test(k)]))
    # Secondary checks after observing a gradient across motion quartiles.
    for tag, subset in [
        ("720", [r for r in records.values() if r["height"] == 720]),
        ("1080", [r for r in records.values() if r["height"] == 1080]),
        ("gaming", [r for r in records.values() if r["category"] == "Gaming"]),
        ("animation", [r for r in records.values() if r["category"] == "Animation"]),
        ("raw", list(controls.values())),
    ]:
        ordered = sorted(subset, key=lambda r: float(metrics[r["id"]]["motion"]))
        cut = len(ordered) // 2
        groups.append(stats(tag + "_low_motion", ordered[:cut]))
        groups.append(stats(tag + "_high_motion", ordered[cut:]))
    write(out / "diagnostics.csv", groups)
    matched_main = [r for r in records.values() if r["mpeg1_est_bytes"]]
    print(
        "B2 count at matched size / nearest quality",
        sum(r["b"] == 2 for r in matched_main),
        sum(r["nearest_b"] == 2 for r in matched_main),
    )
    ends = []
    for r in matched_main:
        pts = [
            p
            for p in data[r["id"]]["MPEG"]
            if p["B"] == r["b"] and p["Q"] in (r["q_low"], r["q_high"])
        ]
        ends.append([p["Bytes"] for p in pts])
    total = sum(r["pata_bytes"] for r in matched_main)
    print(
        "Savings % at smaller and larger measured bracket ends",
        [100 * (1 - total / sum(f(s) for s in ends)) for f in [min, max]],
    )

    old = read("historical.csv")
    print(
        "Historical total and median savings %",
        100
        * (
            1 - sum(int(r["research_bytes"]) for r in old) / sum(int(r["mpeg1_bytes"]) for r in old)
        ),
        statistics.median(
            100 * (1 - int(r["research_bytes"]) / int(r["mpeg1_bytes"])) for r in old
        ),
    )
    archived = historical(old, read("historical-mpeg.csv"))
    print(
        "Historical rematched total and median savings %",
        pooled(archived),
        statistics.median(100 * (1 - r["pata_bytes"] / r["mpeg1_est_bytes"]) for r in archived),
    )
    valid = [r for r in records.values() if r["mpeg1_est_bytes"]]
    cat = collections.defaultdict(list)
    for r in valid:
        cat[r["category"]].append(r)
    print("Mean category saving %", statistics.mean(pooled(rr) for rr in cat.values()))
    print(
        "Raw and H.264 win/loss sign changes",
        sum((controls[k]["saving_pct"] > 0) != (records[k]["saving_pct"] > 0) for k in matched),
        "of",
        len(matched),
    )
    print("Missing brackets", [k for k, r in records.items() if not r["mpeg1_est_bytes"]])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=pathlib.Path)
    parser.add_argument("--from-dir", type=pathlib.Path)
    args = parser.parse_args()
    args.output.mkdir(exist_ok=True, parents=True)
    diagnostics(args.output, args.from_dir)
