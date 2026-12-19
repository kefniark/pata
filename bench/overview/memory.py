"""Sample anonymous memory in fresh Linux processes with resident inputs."""
import csv
import ctypes
import gc
import multiprocessing
import os
from pathlib import Path
import subprocess
import sys
from time import perf_counter_ns

import collect
import reference


def anonymous():
    text = Path("/proc/self/smaps_rollup").read_text()
    return int(text.split("Anonymous:")[1].split()[0])


def external(path, workers):
    def resident():
        nonlocal baseline, start
        gc.collect()
        ctypes.CDLL(None).malloc_trim(0)
        baseline = anonymous()
        start = perf_counter_ns()

    baseline = start = 0
    cls = reference.PFV if path.suffix == ".pfv" else reference.FFmpeg
    decoder = cls(path, workers, resident)
    try:
        peak = baseline
        frames = 0
        for _ in decoder.pictures():
            if not frames:
                cold = (perf_counter_ns() - start) / 1e6
            frames += 1
            peak = max(peak, anonymous())
        assert frames == 30 and peak > baseline > 0
        return peak - baseline, cold
    finally:
        decoder.close()


def measure(job):
    root, key, codec, n = job
    path = root / "media" / (key + "." + collect.SUFFIX[codec])
    if codec == "pata":
        source = collect.files[key, "pata"]
        raw = root / "raw" / (key + ".yuv")
        timer = root / "measure"
        result = subprocess.check_output([timer, str(n), source["width"], source["height"],
                                          path, raw], text=True).split(",")
        expected = source["yuv_sse"]
        assert result[3] == expected
        cold = float(result[2])
        delta = int(result[1]) - int(result[0])
    else:
        delta, cold = external(path, n)
    return key, codec, n, delta, cold


if __name__ == "__main__":
    if not __debug__ or os.environ.get("OPENBLAS_NUM_THREADS") != "1":
        raise SystemExit("Enable assertions and set OPENBLAS_NUM_THREADS=1")
    root = Path(sys.argv[1]).resolve()
    jobs = [(root, key, codec, n) for key in sorted(collect.pilots)
            for codec, workers in collect.WORKERS.items() for n in workers]
    # Fork before any decoder is opened. Each process handles exactly one clip.
    with multiprocessing.get_context("fork").Pool(4, maxtasksperchild=1) as pool:
        with open(sys.argv[2], "w", newline="") as output:
            writer = csv.writer(output, lineterminator="\n")
            writer.writerow(["id", "codec", "workers", "delta_kib", "cold_ms"])
            for row in pool.imap(measure, jobs, chunksize=1):
                writer.writerow(row)
