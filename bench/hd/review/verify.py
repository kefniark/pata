"""Re-encode frozen review excerpts. A scratch cache and FFmpeg are required."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import subprocess
import tempfile

from report import BENCH, db, windows
from fetch import fetch
from review import decode_args

ROOT = BENCH.parent


def verify(k, row, cache, work, exe):
    src, window = windows[k]
    fetch(src, cache)
    args = [exe] + [str(db[k][f]) for f in ("Width", "Height", "Frames")]
    with tempfile.TemporaryFile(dir=work) as raw:
        subprocess.run(decode_args(src, window, cache), stdout=raw, check=True)
        raw.seek(0)
        sample = json.loads(subprocess.check_output([*args, "pata"], stdin=raw))
        assert sample["Packet"] == row["packet"], k
        assert sample["SHA256"] == row["sha256"] == db[k]["SHA256"], k
        assert sample["Pata"]["Bytes"] == row["bytes"] and sample["Quality"] == row["quality"], k
        for point in row["added"]:
            raw.seek(0)
            cmd = [*args, "mpeg", str(point["B"]), str(point["Q"])]
            assert json.loads(subprocess.check_output(cmd, stdin=raw)) == point, k
    print(k, flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cache", type=Path)
    parser.add_argument("--id", help="verify just this review ID")
    parser.add_argument("--jobs", type=int, default=6)
    args = parser.parse_args()
    rows = json.loads((BENCH / "hd/review/points.json").read_text())
    if args.id:
        rows = {args.id: rows[args.id]}
    args.cache.mkdir(exist_ok=True, parents=True)
    with tempfile.TemporaryDirectory() as tmp, ThreadPoolExecutor(args.jobs) as pool:
        work = Path(tmp)
        exe = work / "paired"
        subprocess.run(["go", "build", "-o", exe, "./bench/cmd/paired"], cwd=ROOT, check=True)
        jobs = [pool.submit(verify, k, row, args.cache, work, exe) for k, row in rows.items()]
        for job in jobs:
            job.result()


if __name__ == "__main__":
    main()
