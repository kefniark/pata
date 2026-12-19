"""Validate every post-start poll, then pool gaps between delivered frames."""
import csv
import gzip
import sys
from collections import defaultdict
from itertools import product
from math import ceil
from pathlib import Path
from statistics import median

HERE = Path(__file__).resolve().parent
DEPTHS = (0, 2, 4)
REPLAYS = {(1, 30): 2, (1, 60): 3, (2, 60): 3}


def parse(row, count):
    """Include all empty ticks in the gap to the next successful poll."""
    hz = int(row["hz"])
    prev = 0
    gaps, polls, wakes = [], [], []
    repeats = boundary = late = missed = 0
    for tick, sample in enumerate(row["ticks"].split(), 1):
        index, state, wake, duration, end = sample.split(",")
        frame, wake, duration, end = map(int, (index, wake, duration, end))
        assert frame == len(gaps) + 1 and state in ("true", "false")
        assert end == tick * 1_000_000_000 // hz + wake + duration
        assert duration >= 0 and end > prev
        polls.append(duration)
        wakes.append(wake)
        delayed = wake >= 1_000_000_000 // hz
        late += delayed
        missed += delayed or state == "false"
        if state == "false":
            repeats += 1
            boundary += frame % 30 < 2
        else:
            gaps.append(end - prev)
            prev = end
    assert len(gaps) == count - 1
    for name, value in (("repeats", repeats), ("first_two", boundary),
                        ("late", late), ("missed", missed),
                        ("max_poll_ns", max(polls)), ("max_wake_ns", max(wakes))):
        assert int(row[name]) == value, (row["id"], name)
    return gaps, polls


def percentile(times, fraction=.99):
    return sorted(times)[ceil(len(times) * fraction) - 1]


def summarize(rows, frames):
    gaps, polls = [], []
    worst = (0, "", 0)
    for row in rows:
        key = row["id"]
        g, p = parse(row, frames[key])
        gaps.extend(g)
        polls.extend(p)
        worst = max(worst, (max(g), key, g.index(max(g)) + 1))

    def values(name):
        return [int(r[name]) for r in rows]

    hz = int(rows[0]["hz"])
    cpu = sum(values("cpu_ns")) / (len(gaps) + len(rows))
    storage = int(rows[0]["depth"]) * 1920*1080*3 // 2
    long_gaps = sum(g*hz > 1_500_000_000 for g in gaps)
    return (f"{len(gaps):5} {median(values('start_ns'))/1e6:7.2f} "
            f"{percentile(gaps)/1e6:7.2f} {percentile(gaps, .999)/1e6:7.2f} {max(gaps)/1e6:7.2f} {long_gaps:4} "
            f"{sum(values('repeats')):4} {sum(values('late')):4} "
            f"{percentile(polls)/1e3:8.2f} {max(polls)/1e3:9.2f} "
            f"{cpu/1e6:5.2f} {storage/2**20:6.2f} {worst[1]} #{worst[2]}")


def report(path):
    with (HERE / "../../encoding/trials.csv").open() as f:
        frames = {r["id"]: int(r["frames"]) for r in csv.DictReader(f)
                  if r["height"] == "1080" and r["variant"] == "baseline"}
    assert len(frames) == 24 and sum(frames.values()) == 1301
    expected = {(n, hz, d, k, t) for (n, hz), runs in REPLAYS.items()
                for d, k, t in product(DEPTHS, frames, range(1, runs + 1))}
    groups = defaultdict(list)
    with gzip.open(path, "rt") as f:
        for row in csv.DictReader(f):
            key = tuple(int(row[k]) for k in ("workers", "hz", "depth"))
            expected.remove((*key, row["id"], int(row["trial"])))
            groups[key].append(row)
    assert not expected
    print("CPU fps slots  gaps start50   gap99 gap99.9  gapMax long  rpt late  poll99µs pollMaxµs CPU/f bufMiB worst")
    for key in sorted(groups):
        print("%3d %3d %5d" % key, summarize(groups[key], frames))


if __name__ == "__main__":
    report(Path(sys.argv[1]) if len(sys.argv) > 1 else HERE / "trials.csv.gz")
