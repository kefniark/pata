"""Check the frame population and summarize group startup and game timing."""
import csv
from collections import defaultdict
from math import ceil
from pathlib import Path
from statistics import mean, median

HERE = Path(__file__).resolve().parent


def read(name):
    with (HERE / name).open(newline="") as f:
        return list(csv.DictReader(f))


clips = {r["id"]: r for r in read("../encoding/trials.csv")}
assert len(clips) == 48


def phases():
    rows = read("phases.csv")
    expected = {(key, p, i): min(30, int(r["frames"]) - 30*i)
                for key, r in clips.items() for p in range(4)
                for i in range(ceil(int(r["frames"]) / 30))}
    for r in rows:
        k = r["id"], int(r["pass"]), int(r["group"])
        assert expected.pop(k) == int(r["count"])
    assert not expected
    print("Warm group stages in ms, one worker")
    print("height stage    groups    mean     p50     p95     max")
    for height in ("720", "1080"):
        for field in ("plan_ns", "key_ns", "next_ns"):
            times = sorted(int(r[field])/1e6 for r in rows if r["pass"] != "0"
                           and clips[r["id"]]["height"] == height
                           and (field != "next_ns" or r["count"] != "1"))
            print(f"{height:>6} {field[:-3]:8} {len(times):6} {mean(times):7.4f} "
                  f"{median(times):7.4f} {times[ceil(.95*len(times))-1]:7.4f} {max(times):7.4f}")


def timing(name, modes):
    groups = defaultdict(dict)
    for r in read(name):
        k = r["id"]
        assert r["height"] == clips[k]["height"] and r["frames"] == clips[k]["frames"]
        key = tuple(r[f] for f in ("height", "workers", "hz", "game_ms"))
        subset = groups[key]
        token = (k, r["mode"], r["trial"])
        assert token not in subset
        subset[token] = r
    print(f"\n{name} · durations in ms, CPU per delivered frame, mean process peak in MiB")
    print("height cores fps game mode     frames repeats first2 late union start50 startMax CPU/f RSS")
    for key, subset in sorted(groups.items()):
        expected = {(k, mode, t) for k, c in clips.items() if c["height"] == key[0]
                    for mode in modes for t in ("1", "2")}
        assert subset.keys() == expected
        for mode in modes:
            rows = [r for r in subset.values() if r["mode"] == mode]

            def values(field):
                return [int(r[field]) for r in rows]

            frames = sum(values("frames"))
            counts = [sum(values(f)) for f in ("repeats", "first_two", "late", "missed")]
            start = values("start_ns")
            cpu = sum(values("cpu_ns")) / frames / 1e6
            print(*key, mode, frames, *counts,
                  f"{median(start)/1e6:.2f} {max(start)/1e6:.2f} {cpu:.2f} {mean(values('rss_kib'))/1024:.2f}")


if __name__ == "__main__":
    phases()
    timing("trials.csv", ("direct", "buffered"))
    timing("depth.csv", ("one", "two"))
