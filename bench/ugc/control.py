"""Paired control on the 30 fps raw sources, using bounded range reads."""

import argparse
import concurrent.futures
import csv
import hashlib
import json
import os
import pathlib
import subprocess
import tempfile
import zlib

from batch import Batch

from fetch import ROOT
from plan import plans


def selected():
    with (ROOT / "raw-headers.csv").open() as f:
        raw = {r["id"]: r for r in csv.DictReader(f)}
    for w in plans():
        r = raw[w["id"]]
        if w["split"] == "review" and not w["excluded"] and r["fps"] == "30":
            if (int(r["width"]), int(r["height"]), r["format"]) != (
                w["width"],
                w["height"],
                "yuv420p",
            ):
                raise ValueError(w["id"])
            yield w, r


def checked_frames(file, window):
    # Specific to this edition's I420 MKVs, one checksummed SimpleBlock per
    # cluster, a 1 microsecond tick and zero relative time within the block.
    # Fail closed if the layout, timestamp, CRC or payload length differs.
    marker = bytes.fromhex("1f43b675 01000000")
    head = file.read(65536)
    pos = head.index(marker)
    file.seek(pos)
    size = window["width"] * window["height"] * 3 // 2
    for index in range(window["first"], window["first"] + window["frames"]):
        prefix = file.read(12)
        if not prefix.startswith(marker):
            raise ValueError("cluster marker")
        length = int.from_bytes(prefix[8:], "big")
        if not size < length < size + 64:
            raise ValueError("cluster length")
        crc = file.read(6)
        b = file.read(length - 6)
        if (
            crc[:2] != b"\xbf\x84"
            or len(b) != length - 6
            or zlib.crc32(b) != int.from_bytes(crc[2:], "little")
        ):
            raise ValueError("invalid cluster CRC")
        if b[0] != 0xE7 or not 0x81 <= b[1] <= 0x84:
            raise ValueError("timestamp")
        end = 2 + (b[1] & 127)
        pts = int.from_bytes(b[2:end], "big")
        if abs(pts * 30 - index * 1000000) > 30:
            raise ValueError(("time mismatch", index, pts))
        n = 3 if size + 4 < 2**21 - 1 else 4
        block = (size + 4 + (1 << (7 * n))).to_bytes(n, "big")
        if b[end:-size] != b"\xa3" + block + b"\x81\0\0\x80":
            raise ValueError("unexpected raw block")
        yield memoryview(b)[-size:]


def run(w, r, exe, batch):
    size = w["width"] * w["height"] * 3 // 2
    start = w["first"] * size
    length = w["frames"] * size + 65536
    with tempfile.TemporaryFile() as file:
        subprocess.run(
            [
                "curl",
                "-fsS",
                "--max-time",
                "240",
                "--retry",
                "2",
                "--max-filesize",
                str(length),
                "-r",
                f"{start}-{start + length - 1}",
                r["url"] + "?generation=" + r["generation"],
            ],
            stdout=file,
            check=True,
        )
        if file.tell() != length:
            raise ValueError("incomplete range")
        file.seek(0)
        sha = hashlib.sha256()
        with subprocess.Popen(
            [str(exe), str(w["width"]), str(w["height"]), str(w["frames"])],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            env=dict(os.environ, GOMAXPROCS="1"),
        ) as proc:
            for frame in checked_frames(file, w):
                sha.update(frame)
                proc.stdin.write(frame)
            proc.stdin.close()
            data = proc.stdout.read()
            if proc.wait() != 0:
                raise ValueError("failed measurement")
    result = json.loads(data)
    if result["SHA256"] != sha.hexdigest():
        raise ValueError("wrong pixels")
    batch.save(r["id"], result)
    return r["id"]


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("exe", type=pathlib.Path)
    parser.add_argument("output", type=pathlib.Path)
    parser.add_argument("--jobs", type=int, default=2)
    parser.add_argument("--id")
    parser.add_argument("--resume", action="store_true", help="continue the same batch")
    args = parser.parse_args()
    batch = Batch(args, __file__, "control.json")
    with concurrent.futures.ThreadPoolExecutor(args.jobs) as pool:
        tasks = {
            pool.submit(run, w, r, args.exe.resolve(), batch): r["id"]
            for w, r in selected()
            if (not args.id or r["id"] == args.id) and batch.pending(r["id"])
        }
        if not tasks and not args.resume:
            parser.error("no eligible inputs")
        failures = []
        for f in concurrent.futures.as_completed(tasks):
            try:
                print(f.result(), flush=True)
            except Exception as e:
                print(tasks[f], str(e), flush=True)
                failures.append(tasks[f])
        if failures:
            raise SystemExit("failed: " + ",".join(failures))
