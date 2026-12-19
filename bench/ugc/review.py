"""Run a frozen Pata/MPEG-1 comparison on review clips only."""

import argparse
import concurrent.futures
import csv
import json
import os
import pathlib
import random
import subprocess

from batch import Batch

from fetch import ROOT, digest, rows
from plan import plans


def decode_args(row, window, cache):
    path = cache / (row["id"] + ".mp4")
    if digest(path) != (row["md5"], row["sha256"]):
        raise ValueError("input integrity " + row["id"])
    start, length = window["first"], window["frames"]
    return [
        "ffmpeg",
        "-nostdin",
        "-xerror",
        "-v",
        "error",
        "-threads",
        "1",
        "-i",
        str(path),
        "-map",
        "0:v:0",
        "-vf",
        f"trim=start_frame={start}:end_frame={start + length}",
        "-threads",
        "1",
        "-fps_mode",
        "passthrough",
        "-pix_fmt",
        "yuv420p",
        "-f",
        "rawvideo",
        "-",
    ]


def run(row, window, cache, exe):
    args = decode_args(row, window, cache)
    length = window["frames"]
    with subprocess.Popen(args, stdout=subprocess.PIPE) as src:
        p = subprocess.run(
            [str(exe), str(window["width"]), str(window["height"]), str(length)],
            stdin=src.stdout,
            stdout=subprocess.PIPE,
            env=dict(os.environ, GOMAXPROCS="1"),
        )
        src.stdout.close()
        if src.wait() != 0 or p.returncode != 0:
            raise RuntimeError("comparison failed " + row["id"])
    return json.loads(p.stdout)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cache", type=pathlib.Path)
    parser.add_argument("exe", type=pathlib.Path)
    parser.add_argument("output", type=pathlib.Path)
    parser.add_argument("--jobs", type=int, default=2)
    parser.add_argument("--id")
    parser.add_argument("--resume", action="store_true", help="continue the same batch")
    args = parser.parse_args()
    batch = Batch(args, __file__, "points.json")
    work = []
    with (ROOT / "windows.csv").open() as f:
        locked = list(csv.DictReader(f))
    for row, window, expected in zip(rows(), plans(), locked, strict=True):
        if {k: str(v) for k, v in window.items()} != expected:
            raise ValueError("window drift")
        if window["split"] != "review" or window["excluded"]:
            continue
        if args.id and row["id"] != args.id:
            continue
        if not batch.pending(row["id"]):
            continue
        work.append((row, window))
    if not work and not args.resume:
        parser.error("no eligible review inputs")
    random.Random(217).shuffle(work)
    failures = []
    with concurrent.futures.ThreadPoolExecutor(args.jobs) as pool:
        futures = {pool.submit(run, r, w, args.cache, args.exe.resolve()): r["id"] for r, w in work}
        for i, f in enumerate(concurrent.futures.as_completed(futures)):
            name = futures[f]
            try:
                result = f.result()
                batch.save(name, result)
                print(i + 1, name, flush=True)
            except Exception as e:
                failures.append(name)
                print("failed", name, str(e), flush=True)
    if failures:
        raise SystemExit("failed: " + ",".join(failures))


if __name__ == "__main__":
    main()
