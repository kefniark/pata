"""Verify all timed packets against the accepted HD streams and summarize the run."""

import csv
from pathlib import Path
from statistics import mean

HERE = Path(__file__).resolve().parent


def read(path):
    with (HERE / path).open(newline="") as f:
        return list(csv.DictReader(f))


def verify():
    windows = {r["id"]: r for r in read("../../ugc/windows.csv")}
    pilot = {r["id"] for r in read("../../ugc/pilot.csv")}
    reference = {r["id"]: r for r in read("../rdc/clips.csv") if r["variant"] == "motion"}
    assert reference.keys() == pilot
    reference.update({r["id"]: r for r in read("../rdc/longmotion.csv")})
    assert len(reference) == 48
    runs = {("baseline", "1"): {}, ("current", "1"): {}, ("current", "4"): {}}
    for row in read("trials.csv"):
        run = runs[row["variant"], row["workers"]]
        key = row["id"]
        assert key not in run, key
        assert row["height"] == windows[key]["height"], key
        assert row["frames"] == ("30" if key in pilot else windows[key]["frames"]), key
        for field in ("sha256", "bytes"):
            assert row[field] == reference[key][field], (key, field)
        run[key] = row
    for run in runs.values():
        assert run.keys() == reference.keys()
    return runs


def report(runs):
    print("height variant  workers clips frames wall_ms/f cpu_ms/f speedup mean_peak_MiB alloc_GB")
    for height in ("720", "1080", "all"):
        for (variant, workers), run in runs.items():
            rows = [r for r in run.values() if height == "all" or r["height"] == height]
            frames = sum(int(r["frames"]) for r in rows)
            wall = sum(int(r["wall_ns"]) for r in rows) / frames / 1e6
            cpu = sum(int(r["cpu_ns"]) for r in rows) / frames / 1e6
            peak = mean(int(r["rss_kib"]) for r in rows) / 1024
            alloc = sum(int(r["allocated"]) for r in rows) / 1e9
            if variant == "baseline":
                baseline = wall
            print(f"{height:>6} {variant:8} {workers:>7} {len(rows):5} {frames:6} "
                  f"{wall:9.2f} {cpu:8.2f} {baseline/wall:6.2f}x {peak:13.1f} {alloc:8.3f}")


if __name__ == "__main__":
    report(verify())
