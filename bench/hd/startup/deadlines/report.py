"""Compare producer readiness against scheduled polls, independently of late wakes."""
import csv
import gzip
import sys
from collections import defaultdict
from math import ceil
from pathlib import Path
from statistics import median

HERE = Path(__file__).resolve().parent
TWO = ("shared", "yield", "extra", "single")
THREE = ("shared", "spare", "three")
TESTS = {
    "screen": (3, 4, TWO),
    "reserve": (2, 4, THREE),
    "load": (2, 8, THREE),
    "siblings": (2, 4, TWO),
    "copy4": (2, 4, ("staged",)),
    "copy8": (2, 8, ("staged",)),
}


def frames():
    with (HERE / "../../encoding/trials.csv").open() as f:
        counts = {r["id"]: int(r["frames"]) for r in csv.DictReader(f)
                  if r["variant"] == "baseline" and r["height"] == "1080"}
    assert len(counts) == 24 and sum(counts.values()) == 1301
    return counts


def percentile(values, p):
    return sorted(values)[ceil(len(values)*p) - 1] / 1e6


def summarize(rows, counts, handoff=False):
    if handoff:
        starts = [int(row["start_ns"]) for row in rows]
        print(f"{len(starts)} starts p50 {median(starts)/1e6:6.2f} p95 {percentile(starts,.95):6.2f} "
              f"p99 {percentile(starts,.99):6.2f} worst {max(starts)/1e6:6.2f}")
    if counts is None:
        assert all(not row["ticks"] and int(row["start_ns"]) > 0 for row in rows)
        return
    gaps, margins, wakes, postpoll = [], [], [], []
    repeats = cpu = bad_ticks = 0
    finished, copies, elapsed = [], [], []
    for row in rows:
        key = row["id"]
        cpu += int(row["cpu_ns"])
        previous = 0
        index = 1
        target = None
        empty = worst = 0
        for tick, sample in enumerate(row["ticks"].split(), 1):
            frame, state, wake, poll, end, ready, *tail = sample.split(",")
            wake, poll, end, ready = map(int, (wake, poll, end, ready))
            assert int(frame) == index and state in ("true", "false")
            due = tick * 1_000_000_000 // 60
            assert end == due + wake + poll and end > previous
            assert ready > -int(row["start_ns"])
            wakes.append(wake)
            worst = max(worst, wake)
            # Time left in the tick after the game thread obtained its poll result.
            postpoll.append((tick+1) * 1_000_000_000 // 60 - end)
            if handoff or row["mode"] == "staged":
                finish, = map(int, tail)
                assert finish >= end + int(row["game"])*1_000_000
                slack = (tick+1) * 1_000_000_000 // 60 - finish
                bad_ticks += state == "false" or slack < 0
                finished.append(slack)
                elapsed.append(finish - due)
                if state == "true":
                    copies.append(poll)
            else:
                assert not tail
            if target is None:
                target = due
                published = ready
            assert published == ready
            if state == "false":
                empty += 1
                continue
            assert ready <= end
            # A retry must not give this picture a new deadline.
            margins.append(target - ready)
            gaps.append(end - previous)
            previous, target = end, None
            index += 1
        assert index == counts[key] and target is None
        assert empty == int(row["repeats"]) and worst == int(row["max_wake_ns"])
        repeats += empty

    print(f"{len(gaps):5} {repeats:5} {sum(x<0 for x in margins):5} "
          f"{min(margins)/1e6:7.2f} {percentile(margins,.01):7.2f} "
          f"{percentile(gaps,.99):7.2f} {percentile(gaps,.999):7.2f} {max(gaps)/1e6:7.2f} "
          f"{max(wakes)/1e6:7.2f} {min(postpoll)/1e6:7.2f} {cpu/1e6/(len(gaps)+len(rows)):6.2f}")
    if handoff:
        print(f"  {sum(g > 25_000_000 for g in gaps)} gaps over 25 ms. "
              f"{bad_ticks}/{len(finished)} ticks with an empty poll or CPU overrun.")
    if finished:
        print(f"  Poll with copy p99 {percentile(copies,.99):.2f} ms, max {max(copies)/1e6:.2f} ms."
              f" From scheduled tick to finish p99 {percentile(elapsed,.99):.2f} ms, max {max(elapsed)/1e6:.2f} ms."
              f" Finish margin p01 {percentile(finished,.01):.2f} ms, min {min(finished)/1e6:.2f} ms,"
              f" {sum(x < 0 for x in finished)} overruns.")

        return dict(workers=int(rows[0]["workers"]), starts=len(rows), intervals=len(gaps),
                    startup_ms=round(median(int(r["start_ns"]) for r in rows)/1e6, 3),
                    gap99_ms=round(percentile(gaps,.99), 3),
                    gap999_ms=round(percentile(gaps,.999), 3),
                    worst_ms=round(max(gaps)/1e6, 3), repeats=repeats,
                    late=sum(x < 0 for x in margins), tick99_ms=round(percentile(elapsed,.99), 3),
                    worst_tick_ms=round(max(elapsed)/1e6, 3),
                    overruns=sum(x < 0 for x in finished),
                    cpu_ms=round(cpu/1e6/(len(gaps)+len(rows)), 3))


def report(path, handoff=False):
    counts = frames()
    print("Milliseconds. Late counts pictures ready after the scheduled first poll.")
    print("test     mode      gaps empty  late minLead p01Lead   gap99 gap99.9  maxGap maxWake minLeft CPU/f")
    tests = TESTS
    if handoff:
        tests = {
            "handoff": (6, 4, ("previous1", "current1", "yield1", "previous2", "current2")),
            "paired": (4, 4, ("previous1", "final1", "previous2", "final2")),
            "starts": (16, 4, ("previous1", "final1", "previous2", "final2")),
        }
    for test, (passes, game, modes) in tests.items():
        groups = defaultdict(list)
        for run in range(1, passes+1):
            expected = {(mode, key) for mode in modes for key in counts}
            with gzip.open(path / f"{test}-{run}.csv.gz", "rt") as f:
                for row in csv.DictReader(f):
                    expected.remove((row["mode"], row["id"]))
                    assert int(row["game"]) == game and int(row["trial"]) == run
                    if handoff:
                        assert row["workers"] == row["procs"] == row["mode"][-1]
                    groups[row["mode"]].append(row)
            assert not expected
        for mode in modes:
            print(f"{test:8} {mode:8}", end=" ")
            if handoff:
                for key in counts:
                    cpus = [row["cpus"] for row in groups[mode] if row["id"] == key]
                    sets = 3 if test == "handoff" and mode.endswith("1") else 2
                    assert len(set(cpus)) == sets and all(cpus.count(c) == passes//sets for c in cpus)
            summarize(groups[mode], None if test == "starts" else counts, handoff)


if __name__ == "__main__":
    handoff = "--handoff" in sys.argv
    args = [arg for arg in sys.argv[1:] if arg != "--handoff"]
    folder = HERE.parent / "handoff" if handoff else HERE
    report(Path(args[0]) if args else folder / "trials", handoff)
