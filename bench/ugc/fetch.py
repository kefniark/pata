"""Fetch pinned YouTube-UGC objects into an explicit local cache. Python 3.10+, curl."""

import argparse
import concurrent.futures
import csv
import hashlib
import pathlib
import random
import shutil
import subprocess

ROOT = pathlib.Path(__file__).resolve().parent


def rows():
    with (ROOT / "manifest.csv").open(encoding="utf8") as f:
        return list(csv.DictReader(f))


def digest(path):
    md5, sha = hashlib.md5(), hashlib.sha256()
    with path.open("rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            md5.update(block)
            sha.update(block)
    return md5.hexdigest(), sha.hexdigest()


def fetch(row, folder):
    key = row["id"]
    path = folder / (key + ".mp4")
    tmp = path.with_suffix(".part")
    if not path.exists():
        if shutil.disk_usage(folder).free < int(row["bytes"]) + 4 * 1024**3:
            raise RuntimeError("insufficient scratch space")
        subprocess.run(
            [
                "curl",
                "-fsS",
                "--retry",
                "3",
                "--max-time",
                "300",
                "-o",
                str(tmp),
                row["url"] + "?generation=" + row["generation"],
            ],
            check=True,
        )
    candidate = path if path.exists() else tmp
    md5, sha = digest(candidate)
    if (
        candidate.stat().st_size != int(row["bytes"])
        or md5 != row["md5"]
        or (row.get("sha256") and row["sha256"] != sha)
    ):
        raise ValueError("source integrity failure for " + key)
    if candidate == tmp:
        tmp.replace(path)
    return sha


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cache", type=pathlib.Path)
    parser.add_argument("--jobs", type=int, default=3)
    parser.add_argument("--id")
    parser.add_argument("--split", choices=["review", "holdout", "all"], default="review")
    args = parser.parse_args()
    args.cache.mkdir(parents=True, exist_ok=True)
    work = [
        r
        for r in rows()
        if (not args.id or args.id == r["id"]) and args.split in ("all", r["split"])
    ]
    if not work:
        parser.error("no matching IDs in this split")
    random.Random(101).shuffle(work)
    with concurrent.futures.ThreadPoolExecutor(args.jobs) as pool:
        futures = {pool.submit(fetch, r, args.cache): r["id"] for r in work}
        errors = []
        for f in concurrent.futures.as_completed(futures):
            try:
                print(futures[f], f.result(), flush=True)
            except Exception as e:
                errors.append(futures[f])
                print("ERROR", futures[f], str(e), flush=True)
        if errors:
            raise SystemExit("failed: " + ",".join(errors))


if __name__ == "__main__":
    main()
