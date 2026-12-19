"""Audit the full decoded duration without running a codec under test."""

import argparse
import concurrent.futures
import csv
import hashlib
import math
import pathlib
import re
import subprocess

from fetch import digest, rows


def inspect(row, cache):
    name = row["id"]
    path = cache / (name + ".mp4")
    md5, sha = digest(path)
    if (
        path.stat().st_size != int(row["bytes"])
        or md5 != row["md5"]
        or (row.get("sha256") and row["sha256"] != sha)
    ):
        raise ValueError("bad source " + name)
    cmd = [
        "ffmpeg",
        "-hide_banner",
        "-nostdin",
        "-xerror",
        "-nostats",
        "-threads",
        "1",
        "-i",
        str(path),
        "-map",
        "0:v:0",
        "-vf",
        "showinfo=checksum=0,scale=64:36:flags=area,format=gray",
        "-fps_mode",
        "passthrough",
        "-threads",
        "1",
        "-f",
        "rawvideo",
        "-",
    ]
    p = subprocess.run(cmd, capture_output=True, check=True)
    log = p.stderr.decode("utf8", "replace")
    meta = re.findall(
        r" n:\s*(\d+) pts:\s*(-?\d+) pts_time:(\S+) .*?fmt:(\S+).*? s:(\d+)x(\d+) i:(\w)", log
    )
    n = len(meta)
    if n < 2 or len(p.stdout) != n * 2304 or any(int(r[0]) != i for i, r in enumerate(meta)):
        raise ValueError("frame accounting " + name)
    fmt, w, h, scan = meta[0][3:]
    stable = all(r[3:] == meta[0][3:] for r in meta)
    t = [int(r[1]) for r in meta]
    delta = [b - a for a, b in zip(t, t[1:])]
    if min(delta) <= 0:
        raise ValueError("non-monotonic PTS " + name)
    fps = re.search(r"config in .*frame_rate: (\d+/\d+)", log).group(1)
    frames = [p.stdout[i : i + 2304] for i in range(0, len(p.stdout), 2304)]
    motion = [math.dist(x, y) / 48 for x, y in zip(frames, frames[1:])]
    # RMS horizontal luma differences on adjacent pairs of the downsample.
    detail = [math.dist(x[0::2], x[1::2]) / math.sqrt(1152) for x in frames]
    low = sum(sum(x) < 2304 * 5 for x in frames)
    # Retain only temporary 16x9 luma signatures at 20 normalized timestamps.
    sig = [
        bytes(
            v
            for y in range(2, 36, 4)
            for v in frames[(2 * j + 1) * n // 40][y * 64 + 2 : y * 64 + 64 : 4]
        )
        for j in range(20)
    ]
    info = dict(
        id=name,
        sha256=sha,
        width=int(w),
        height=int(h),
        format=fmt,
        scan=scan,
        stable=int(stable),
        fps=fps,
        pts_step_range=max(delta) - min(delta),
        frames=n,
        span_s=round(float(meta[-1][2]) - float(meta[0][2]), 5),
        thumb_sha256=hashlib.sha256(p.stdout).hexdigest(),
        detail=round(sum(detail) / n, 3),
        motion=round(sum(motion) / (n - 1), 3),
        peak_change=round(max(motion), 3),
        repeats=sum(v == 0 for v in motion),
        dark=low,
    )
    return info, sig


def report(items, output):
    results = [row for row, _ in items]
    for row, sig in items:
        # Check aligned and shifted versions, requiring at least half a clip.
        # A sparse first pass skips implausible neighbors.
        nearest = 256.0
        match = ""
        for other, ref in items:
            if row is other:
                continue
            for lag in range(-10, 11):
                start = max(0, -lag)
                end = min(20, 20 - lag)
                if math.dist(sig[start][::8], ref[start + lag][::8]) > 65:
                    continue
                score = sum(math.dist(sig[j], ref[j + lag]) for j in range(start, end)) / (
                    12 * (end - start)
                )
                if score < nearest:
                    nearest, match = score, other["id"]
        row.update(
            overlap_candidate=match if nearest <= 8 else "",
            overlap_rms=round(nearest, 3) if nearest <= 8 else "",
        )
    with output.open("w", encoding="utf8") as f:
        writer = csv.DictWriter(f, results[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(results)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cache", type=pathlib.Path)
    parser.add_argument("output", type=pathlib.Path)
    parser.add_argument("--jobs", type=int, default=4)
    args = parser.parse_args()
    with concurrent.futures.ThreadPoolExecutor(args.jobs) as pool:
        items = list(pool.map(lambda r: inspect(r, args.cache), rows()))
    report(items, args.output)
