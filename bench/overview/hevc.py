"""Measure H.265 on the same 30-frame windows as the HD comparison."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import csv
import hashlib
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory

from extend import point, read


def measure(src, window, digest, target, cache):
    key = src["id"]
    with TemporaryDirectory() as tmp:
        folder = Path(tmp)
        raw = folder / "pilot.yuv"
        start = int(window["first"])
        subprocess.run([
            "ffmpeg", "-nostdin", "-v", "error", "-xerror", "-threads", "1",
            "-i", cache / (key + ".mp4"), "-map", "0:v:0",
            "-vf", f"trim=start_frame={start}:end_frame={start+30}",
            "-threads", "1", "-fps_mode", "passthrough", "-pix_fmt", "yuv420p",
            "-f", "rawvideo", raw,
        ], check=True)
        if hashlib.sha256(raw.read_bytes()).hexdigest() != digest:
            raise ValueError(f"Pilot input changed for {key}")

        # Lower CRF usually gives lower error. Require an observed bracket
        # one step wide even if the encoder's curve is locally non-monotonic.
        lo, hi = -1, 52
        samples = {}
        while hi - lo > 1:
            q = (lo + hi) // 2
            samples[q] = point(raw, "hevc", q, int(src["width"]), int(src["height"]), folder)
            if samples[q][1] <= target:
                lo = q
            else:
                hi = q
        if lo not in samples or hi not in samples:
            raise ValueError(f"HEVC could not bracket {key}")
        print(key, lo, hi, file=sys.stderr, flush=True)
        return [(key, "hevc", q, *samples[q]) for q in sorted(samples)]


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cache", type=Path, help="directory of pinned ID.mp4 sources")
    parser.add_argument("--jobs", type=int, default=2)
    args = parser.parse_args()
    sources = {r["id"]: r for r in read("files.csv") if r["codec"] == "pata"}
    windows = {r["id"]: r for r in read("../ugc/windows.csv")}
    targets = {r["id"]: int(r["sse"]) for r in read("../hd/rdc/clips.csv")
               if r["variant"] == "motion"}
    writer = csv.writer(sys.stdout, lineterminator="\n")
    writer.writerow(["id", "variant", "q", "bytes", "yuv_sse", "psnr_db"])
    with ThreadPoolExecutor(args.jobs) as pool:
        jobs = []
        for row in read("motion.csv"):
            key = row["id"]
            jobs.append(pool.submit(measure, sources[key], windows[key], row["raw_sha256"],
                                    targets[key], args.cache))
        for job in jobs:
            writer.writerows(job.result())
