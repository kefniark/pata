"""Recompute the 48-window comparison offline."""

import csv
import hashlib
import json
from pathlib import Path
import statistics
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1] / "ugc"))
import analyze
import fetch
from plan import plans


def selection():
    buckets = {}
    for win in sorted(plans(), key=lambda w: hashlib.sha256(w["id"].encode()).digest()):
        if win["split"] == "review" and not win["excluded"]:
            buckets.setdefault((win["id"].split("_")[0], win["height"]), []).append(win)
    return {b[i]["id"]: (i, b[i]) for i in (0, 1) for b in buckets.values()}


def main():
    chosen = selection()
    sources = {r["id"]: r for r in fetch.rows()}
    data = json.loads((HERE / "points.json").read_text())
    previous = json.loads((HERE.parent / "rebuild/points.json").read_text())
    if len(chosen) != 48 or data.keys() != chosen.keys():
        raise ValueError("unexpected selection")
    with (HERE.parents[1] / "ugc/audit.csv").open() as f:
        motion = {r["id"]: float(r["motion"]) for r in csv.DictReader(f)}
    order = sorted(chosen, key=motion.get)
    writer = csv.writer(sys.stdout, lineterminator="\n")
    writer.writerow(
        [
            "encoder",
            "group",
            "clips",
            "wins",
            "saved40",
            "pata_bytes",
            "mpeg1_est_bytes",
            "total_pct",
            "median_pct",
            "mean_psnr",
            "mean_y_psnr",
            "encode_cpu_s",
        ]
    )
    for name in ("layout", "hd"):
        records = []
        for key, (index, win) in chosen.items():
            v = data[key]
            if (
                v["SHA256"] != previous[key]["SHA256"]
                or v["layout"]["SSE"] != previous[key]["Pata"]["SSE"]
            ):
                raise ValueError("source or control drift " + key)
            for b in (0, 2):
                if not analyze.interpolate([p for p in v["MPEG"] if p["B"] == b], v[name]["SSE"]):
                    raise ValueError("missing MPEG-1 bracket " + key)
            r = analyze.score(sources[key], win, dict(v, Pata=v[name]))
            r["split"] = index
            r["motion"] = order.index(key) // 12
            records.append(r)
        for group, field, value in [
            ("all", None, None),
            ("pilot", "split", 0),
            ("outside", "split", 1),
            ("720p", "height", 720),
            ("1080p", "height", 1080),
            ("gaming", "category", "Gaming"),
            ("lowest-motion", "motion", 0),
            ("highest-motion", "motion", 3),
        ]:
            rows = [r for r in records if not field or r[field] == value]
            s = analyze.stats(group, rows)
            cpu = sum(data[r["id"]][name]["CPUus"] for r in rows)
            writer.writerow(
                [
                    name,
                    group,
                    len(rows),
                    s["wins"],
                    s["saved40"],
                    s["pata_bytes"],
                    s["mpeg1_est_bytes"],
                    s["total_pct"],
                    s["median_pct"],
                    s["mean_psnr"],
                    round(statistics.mean(r["pata_y_psnr"] for r in rows), 3),
                    round(cpu / 1e6, 3),
                ]
            )


if __name__ == "__main__":
    main()
