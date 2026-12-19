"""Check the fixed clip set, replay every timing trace, and summarize allocations."""
import csv
import gzip
import sys
from collections import defaultdict
from pathlib import Path
from statistics import median

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from deadlines.report import frames, summarize

counts = frames()
path = Path(sys.argv[1]) if len(sys.argv) > 1 else HERE / "trials"


def report(test, passes, modes, total=None):
    groups = defaultdict(list)
    for trial in range(1, passes+1):
        expected = {(key, mode) for key in counts for mode in modes}
        with gzip.open(path / f"{test}-{trial}.csv.gz", "rt") as f:
            for row in csv.DictReader(f):
                key, mode = row["id"], row["mode"]
                expected.remove((key, mode))
                workers = mode[-1] if total is not None else "1"
                assert row["workers"] == row["procs"] == workers
                assert int(row["trial"]) == trial and row["game"] == "4"
                groups[mode].append(row)
        assert not expected
    print(test, "    gaps empty late minLead p01Lead gap99 gap99.9 maxGap maxWake minLeft CPU/f")
    for mode in modes:
        rows = groups[mode]
        if total is not None:
            for key in counts:
                cpus = [r["cpus"] for r in rows if r["id"] == key]
                assert len(set(cpus)) == 2 and all(cpus.count(c) == 2 for c in cpus)
        if total is not None:
            total[mode].extend(rows)
        print(mode, end=" ")
        summarize(rows, counts, True)
        misses = {r["id"] for r in rows if int(r["repeats"])}
        if misses:
            print("  Empty polls on", ", ".join(sorted(misses)))


if (path / "screen-1.csv.gz").exists():
    report("screen", 3, "base ring split soon axis skip thin stage".split())
    report("timing", 2, "base phase2 phase4 phase8 phase6 phase12 phase14 advance".split())
total = defaultdict(list)
for test in ("paired", "confirm"):
    report(test, 4, "base1 ring1 base2 ring2".split(), total)
print("Combined paired runs")
for mode, rows in total.items():
    print(mode, end=" ")
    summarize(rows, counts, True)
    for key in sorted({r["id"] for r in rows if int(r["repeats"])}):
        print(key, sum(int(r["repeats"]) for r in rows if r["id"] == key), "empty polls")
groups = defaultdict(dict)
with (path / "memory.csv").open() as f:
    for row in csv.DictReader(f):
        key = Path(row["packet"]).stem
        group = row["binary"], int(row["workers"])
        assert counts[key] == int(row["frames"]) and key not in groups[group]
        groups[group][key] = int(row["bytes"])
for n in (1, 2):
    for name in ("base.mem", "ring.mem"):
        sizes = groups[name, n]
        assert sizes.keys() == counts.keys()
        print(name, n, f"median allocated per clip {median(sizes.values())/2**20:.3f} MiB")
