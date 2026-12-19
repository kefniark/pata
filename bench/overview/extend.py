"""Complete the reference curves at the Pata encoder's PSNR on the pinned pilot."""
import csv
import hashlib
import math
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory

import numpy as np

HERE = Path(__file__).resolve().parent


def read(path):
    with (HERE / path).open() as f:
        return list(csv.DictReader(f))


def point(raw, variant, q, width, height, folder):
    common = ["ffmpeg", "-nostdin", "-v", "error", "-y", "-threads", "1"]
    command = common + ["-f", "rawvideo", "-pix_fmt", "yuv420p", "-s", f"{width}x{height}",
                        "-r", "30", "-i", raw, "-threads", "1", "-g", "30"]
    if variant == "vp9":
        path = folder / "test.webm"
        args = "-c:v libvpx-vp9 -deadline good -cpu-used 3 -b:v 0 -keyint_min 30 -crf"
    elif variant == "hevc":
        path = folder / "test.mp4"
        args = ("-c:v libx265 -preset medium -x265-params "
                "pools=none:frame-threads=1:scenecut=0:log-level=error -crf")
    elif variant == "h264":
        path = folder / "test.mp4"
        args = "-c:v libx264 -preset medium -sc_threshold 0 -crf"
    else:
        assert variant in ("mpeg2b0", "mpeg2b2")
        path = folder / "test.m2v"
        args = (f"-c:v mpeg2video -bf {variant[-1]} -flags +cgop -sc_threshold 1000000000 "
                "-mbd rd -trellis 2 -q:v")
    subprocess.run(command + args.split() + [str(q), path], check=True)
    decoded = subprocess.check_output(common + ["-i", path, "-pix_fmt", "yuv420p",
                                               "-fps_mode", "passthrough", "-f", "rawvideo", "-"])
    pixels = np.fromfile(raw, dtype=np.uint8)
    assert pixels.size == len(decoded) == width*height*45
    diff = pixels.astype(np.int32) - np.frombuffer(decoded, np.uint8)
    sse = int((diff * diff).sum())
    return path.stat().st_size, sse, f"{10*math.log10(255**2*pixels.size/sse):.7f}"


def extend(raw_dir, writer):
    targets = {r["id"]: int(r["sse"]) for r in read("../hd/rdc/clips.csv")
               if r["variant"] == "motion"}
    sources = {r["id"]: r for r in read("files.csv") if r["codec"] == "pata"}
    digests = {r["id"]: r["raw_sha256"] for r in read("motion.csv")}
    curves = {}
    for r in read("search.csv"):
        curves.setdefault((r["id"], r["variant"]), {})[int(r["q"])] = r
    writer.writerow(["id", "variant", "q", "bytes", "yuv_sse", "psnr_db"])
    with TemporaryDirectory() as tmp:
        for (key, variant), curve in sorted(curves.items()):
            if variant == "pfv" or variant.startswith("mpeg1"):
                continue
            target = targets[key]
            if any(q+1 in curve and int(v["yuv_sse"]) <= target <= int(curve[q+1]["yuv_sse"])
                   for q, v in curve.items()):
                continue
            raw = raw_dir / (key + ".yuv")
            assert hashlib.sha256(raw.read_bytes()).hexdigest() == digests[key]
            src = sources[key]
            q = max(curve)
            encode = lambda step: point(raw, variant, step, int(src["width"]), int(src["height"]), Path(tmp))
            size, sse, _ = encode(q)
            assert size == int(curve[q]["bytes"]) and sse == int(curve[q]["yuv_sse"]) < target
            while sse < target:
                q += 1
                assert q <= {"h264": 51, "vp9": 63}.get(variant, 31)
                size, sse, psnr = encode(q)
                writer.writerow([key, variant, q, size, sse, psnr])


if __name__ == "__main__":
    extend(Path(sys.argv[1]), csv.writer(sys.stdout, lineterminator="\n"))
