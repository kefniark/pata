"""Validate and summarize the 60 Hz player. Trace times use microseconds."""
import csv
import gzip
import json
import math
from pathlib import Path
from statistics import median
import sys


def p99(values):
    return sorted(values)[math.ceil(len(values) * .99) - 1] / 1000


def summarize(sample, frames):
    assert len(sample) == len(frames) and {r['id'] for r in sample} == set(frames)
    starts = [r['start'] for r in sample]
    assert min(starts) > 0
    gaps, ticks = [], []
    repeats = overruns = skipped = 0
    for r in sample:
        previous = 0
        delivered = 1
        last_tick = last_finish = 0
        for i, wake, ok, end, finish in r['ticks']:
            assert i > last_tick and last_finish <= wake <= end
            skipped += i - last_tick - 1
            last_tick, last_finish = i, finish
            due = i * 1e6 / 60
            assert due - 1 <= wake <= due + 1e6/60 + 1 and finish - end >= 3999 and ok in (0, 1)
            ticks.append(finish - due)
            overruns += finish > (i + 1) * 1e6 / 60
            if not ok:
                repeats += 1
                continue
            gaps.append(end - previous)
            delivered += 1
            previous = end
        assert delivered == frames[r['id']] and r['ticks'][-1][2]
    assert len(gaps) == 1277 and min(gaps) > 0
    times = [p99(gaps), max(gaps)/1000, p99(ticks), max(ticks)/1000]
    return [len(starts), len(gaps), median(starts)/1000, p99(starts),
            repeats, skipped, overruns, *[round(t, 3) for t in times]]


if __name__ == '__main__':
    if not __debug__:
        raise SystemExit('Verification requires assertions')
    here = Path(__file__).resolve().parent
    with (here.parent / 'encoding/trials.csv').open() as source:
        frames = {r['id']: int(r['frames']) for r in csv.DictReader(source)
                  if r['height'] == '1080' and r['variant'] == 'baseline'}
    assert len(frames) == 24 and sum(frames.values()) == 1301
    with gzip.open(here / 'pace.json.gz', 'rt') if len(sys.argv) == 1 else open(sys.argv[1]) as f:
        rows = json.load(f)
    assert len(rows) == 144
    writer = csv.writer(sys.stdout, lineterminator='\n')
    writer.writerow(['workers', 'slots', 'starts', 'intervals', 'start_p50_ms', 'start_p99_ms',
                     'repeats', 'skipped', 'overruns', 'gap_p99_ms', 'max_gap_ms', 'tick_p99_ms', 'max_tick_ms'])
    for workers in (1, 2, 4):
        for slots in (1, 2):
            sample = [r for r in rows if r['workers'] == workers and r['buffered'] == (slots == 2)]
            writer.writerow([workers, slots, *summarize(sample, frames)])
