"""Read 4 KiB of each paired raw MKV header. Does not verify the full raw file."""

import concurrent.futures
import csv
import hashlib
import pathlib
import re
import subprocess
import sys

from fetch import ROOT, rows


def header(track):
    url = track["url"] + "?generation=" + track["generation"]
    data = subprocess.check_output(
        [
            "curl",
            "-fsS",
            "-r",
            "0-4095",
            "--max-filesize",
            "4096",
            "--retry",
            "3",
            "--max-time",
            "30",
            url,
        ]
    )
    if len(data) != 4096:
        raise ValueError(track["id"])
    # An incomplete packet is expected in a prefix. Read only the metadata.
    p = subprocess.run(
        ["ffmpeg", "-nostdin", "-hide_banner", "-i", "pipe:0"], input=data, capture_output=True
    )
    log = p.stderr.decode("utf8", "replace")
    m = re.search(r"Video: rawvideo .*?, (\w+).*?, (\d+)x(\d+).*?, ([\d.]+) fps", log)
    if not m:
        raise ValueError((track["id"], log[:500]))
    fmt, w, h, fps = m.groups()
    return dict(
        **track,
        format=fmt,
        width=w,
        height=h,
        fps=fps,
        header_sha256=hashlib.sha256(data).hexdigest(),
    )


def main():
    with (ROOT / "raw-headers.csv").open() as f:
        tracks = [{k: r[k] for k in ("id", "generation", "url")} for r in csv.DictReader(f)]
    if [t["id"] for t in tracks] != [r["id"] for r in rows()]:
        raise ValueError("IDs")
    with concurrent.futures.ThreadPoolExecutor(5) as pool:
        records = list(pool.map(header, tracks))
    with pathlib.Path(sys.argv[1]).open("w") as f:
        out = csv.DictWriter(f, records[0], lineterminator="\n")
        out.writeheader()
        out.writerows(records)


if __name__ == "__main__":
    main()
