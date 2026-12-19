"""Linux collector for the 24-clip comparison. See README.md for inputs."""
import csv
from concurrent.futures import ProcessPoolExecutor
import gzip
import hashlib
import os
from pathlib import Path
import random
import subprocess
import sys

import numpy as np
import reference

HERE = Path(__file__).resolve().parent
SUFFIX = dict(mpeg1="m1v", mpeg2="m2v", h264="mp4", vp9="webm", pfv="pfv",
              pata="pata")
WORKERS = dict(pata=[1, 2, 4], pfv=[1],
               mpeg1=[1, 4], mpeg2=[1, 4], h264=[1, 4], vp9=[1, 4])


def read(name):
    with (HERE / name).open() as f:
        return list(csv.DictReader(f))


files = {(r["id"], r["codec"]): r for r in read("files.csv")}
pilots = {r["id"]: r["raw_sha256"] for r in read("../ugc/pilot.csv")}
current = {r["id"]: r for r in read("motion.csv")}


def go_timer(timer, path, workers):
    lines = subprocess.check_output([timer, str(workers), path], text=True).splitlines()
    digest, _ = lines.pop(0).split(",")
    result = []
    for _ in range(3):
        cpu = int(lines.pop(0))
        values = []
        for i in range(30):
            group, pos, ns = map(int, lines.pop(0).split(","))
            assert group == 0 and i == pos
            values.append(ns)
        result.append((cpu, values))
    assert not lines
    return result, digest


def run(job):
    root, key, codec, n, trial, side = job
    os.sched_setaffinity(0, {8 * side + 2 * i for i in range(n)})
    path = root / "media" / (key + "." + SUFFIX[codec])
    row = files[key, codec]
    digest = hashlib.sha256(path.read_bytes()).hexdigest()
    assert path.stat().st_size == int(row["bytes"])
    # WebM track and segment UIDs can change between muxes. Check decoded SSE.
    assert codec == "vp9" or digest == row["sha256"]
    output = ""
    if codec == "pata":
        timer = root / "current"
        result, output = go_timer(timer, path, n)
        assert output == current[key]["decode_sha256"]
    else:
        raw = np.fromfile(root / "raw" / (key + ".yuv"), np.uint8)
        assert hashlib.sha256(raw).hexdigest() == pilots[key]
        result = reference.measure(path, n, raw, int(row["width"]), int(row["height"]),
                                   int(row["yuv_sse"]))
    return [dict(id=key, codec=codec, workers=n, trial=trial, replay=i, side=side,
                 sha256=digest, pixels=output, cpu_ns=cpu, frame_ns=" ".join(map(str, times)))
            for i, (cpu, times) in enumerate(result, 1)]


def collect(root, output):
    jobs = [(key, codec, n) for key in sorted(pilots)
            for codec, workers in WORKERS.items() for n in workers]
    random.Random(990).shuffle(jobs)
    schedule = [(root, *job, trial, (index + trial - 1) % 2)
                for trial in (1, 2) for index, job in enumerate(jobs)]
    # Each serial queue uses a distinct set of physical cores.
    with ProcessPoolExecutor(1) as a, ProcessPoolExecutor(1) as b:
        pending = [(a, b)[j[-1]].submit(run, j) for j in schedule]
        with gzip.open(output, "wt", newline="") as f:
            for index, job in enumerate(pending):
                rows = job.result()
                if index == 0:
                    writer = csv.DictWriter(f, rows[0], lineterminator="\n")
                    writer.writeheader()
                writer.writerows(rows)
                if index % 24 == 0:
                    print(index, rows[0]["id"], flush=True)


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("Validation requires Python assertions")
    collect(Path(sys.argv[1]).resolve(), sys.argv[2])
