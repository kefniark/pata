"""Summarize the saved trials or new native and browser JSON from check.sh."""
import csv
import gzip
import json
import math
from pathlib import Path
from statistics import mean
import sys

here = Path(__file__).resolve().parent
manifest = json.loads((here / 'manifest.json').read_text())
if not __debug__ or len(manifest) != 24:
    raise SystemExit('Use the pinned manifest and enable assertions')

if len(sys.argv) == 1:
    with gzip.open(here / 'timings.json.gz', 'rt') as source:
        runs = json.load(source)
    assert len(runs) == 8
else:
    runs = {p.stem: json.loads(p.read_text()) for p in map(Path, sys.argv[1:])}

writer = None
for name, data in runs.items():
    assert data.keys() == manifest.keys()
    for h in (720, 1080):
        groups = [a for k, a in data.items() if manifest[k][2] == h]
        assert len(groups) == 12 and all(len(a) == 180 and min(a) >= 0 for a in groups)
        v = sorted(t/1e6 for a in groups for t in a)
        row = dict(build=name, height=h, frames=len(v), mean_ms=round(mean(v), 3),
                   p99_ms=round(v[math.ceil(len(v)*.99)-1], 3), worst_ms=round(max(v), 3),
                   over10=sum(x > 10 for x in v), over60fps=sum(x > 1000/60 for x in v),
                   over30fps=sum(x > 1000/30 for x in v),
                   slow_clips=sum(mean(a) > 1e9/60 for a in groups))
        if writer is None:
            writer = csv.DictWriter(sys.stdout, row, lineterminator='\n')
            writer.writeheader()
        writer.writerow(row)
