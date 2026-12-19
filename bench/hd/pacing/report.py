"""Check recorded frame counts and decoded hashes, then summarize wall and CPU time."""
import csv
import gzip
from collections import Counter
from itertools import product
from math import ceil
from pathlib import Path
from statistics import mean

HERE = Path(__file__).resolve().parent
HD = HERE.parent


def rows(path):
    reader = gzip.open if path.suffix == ".gz" else open
    with reader(path, "rt", newline="") as source:
        return list(csv.DictReader(source))


windows = {r["id"]: r for r in rows(HD.parent / "ugc/windows.csv")}
short = {r["id"] for r in rows(HD / "rdc/clips.csv") if r["variant"] == "motion"}
long = {r["id"] for r in rows(HD / "rdc/longmotion.csv")}
assert len(short) == len(long) == 24 and short.isdisjoint(long)
hashes = {}


def frames(key):
    return 30 if key in short else int(windows[key]["frames"])


def clips(height):
    return {key for key in short | long if int(windows[key]["height"]) == height}


def summary(values):
    ordered = sorted(values)
    return " ".join(f"{ordered[ceil(len(values) * p) - 1] / 1e6:7.3f}"
                    for p in (.50, .95, .99, 1))


def timings(name, heights, workers, variants):
    data = rows(HERE / (name + ".csv.gz"))
    print(f"\n{name}    ms    CPU    mean     p50     p95     p99     max  >10ms   >1/60s  >1/30s")
    expected = set()
    for height, n, variant in product(heights, workers, variants):
        group = (str(height), str(n), variant)
        expected.update(product([group], clips(height), ("1", "2"), ("1", "2", "3")))
        times, cold, after = [], [], []
        misses = Counter()
        cpu = 0
        for row in data:
            if (row["height"], row["workers"], row["variant"]) != group:
                continue
            key = row["id"]
            expected.remove((group, key, row["trial"], row["pass_no"]))
            assert row["sample"] == ("short" if key in short else "long")
            assert hashes.setdefault(key, row["sha256"]) == row["sha256"], key
            values = list(map(int, row["frame_ns"].split()))
            assert len(values) == frames(key) and min(values) >= 0
            cpu += int(row["cpu_ns"])
            times.extend(values)
            if row["pass_no"] == "1":
                cold.append(int(row["cold_ns"]))
            for i, value in enumerate(values):
                if i % 30 >= 2:
                    after.append(value)
                if value > 10_000_000:
                    misses[key, i % 30] += 1
        print(f"{height:4} {n} {variant:6} {cpu/len(times)/1e6:6.3f} {mean(times)/1e6:7.3f}",
              summary(times), f"{sum(misses.values())}/{len(times)}",
              *(sum(t * hz > 1e9 for t in times) for hz in (60, 30)))
        print("  cold first", summary(cold), "after two", summary(after),
              "over 10 ms", sum(v > 10_000_000 for v in after), "/", len(after),
              "top miss by clip and display index", misses.most_common(1))
    assert not expected and len(data) == 6 * len(workers) * len(variants) * sum(
        len(clips(h)) for h in heights)


def game():
    data = rows(HERE / "poll.csv")
    print("\n720p polls    frames  repeats  max poll ms  max startup ms  wakes >10ms  max wake ms")
    for hz, workers in product(("60", "100"), ("1", "4")):
        group = [r for r in data if r["workers"] == workers and r["hz"] == hz]
        assert len(group) == len(clips(720)) and {r["id"] for r in group} == clips(720)
        assert all(int(r["frames"]) == frames(r["id"]) for r in group)

        def total(field):
            return sum(int(r[field]) for r in group)

        def peak(field):
            return f"{max(int(r[field]) for r in group)/1e6:.4f}"

        print(hz, workers, total("frames"), total("repeats"), peak("max_poll_ns"),
              peak("startup_ns"), total("late_wakes"), peak("max_wake_ns"))


if __name__ == "__main__":
    timings("trials", (720, 1080), (1, 4), ("before", "steady"))
    timings("two", (720,), (1, 4), ("steady", "two"))
    timings("isolated", (720,), (2, 4), ("steady",))
    game()
