"""Replay 1080p clips with a CPU plane copy and four milliseconds of game work."""
from concurrent.futures import ThreadPoolExecutor
import csv
import gzip
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
HD = HERE.parent / "hd"
WORKERS = (1, 2, 4)
with (HD / "encoding/trials.csv").open() as f:
    SOURCES = {r["id"]: r for r in csv.DictReader(f)
               if r["height"] == "1080" and r["variant"] == "baseline"}
with gzip.open(HD / "pacing/trials.csv.gz", "rt") as f:
    DIGEST = {r["id"]: r["sha256"] for r in csv.DictReader(f)}
KEYS = sorted(SOURCES)
assert len(KEYS) == 24 and sum(int(s["frames"]) for s in SOURCES.values()) == 1301



def build(work):
    # Producer timestamps are only needed for this benchmark. Keep the
    # timing hooks out of the shipping player and the normal poll timer.
    files = {}
    for name in ("player.go", "bench/cmd/poll/main.go"):
        path = work / name
        path.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(ROOT / name, path)
        files[name] = str(path)
    subprocess.run(["patch", "-s", "--batch", "--fuzz=0", "-p1", "-i", HERE / "trace.patch"],
                   cwd=work, check=True)
    overlay = work / "overlay.json"
    overlay.write_text(json.dumps({"Replace": files}))
    binary = work / "poll"
    subprocess.run(["go", "build", f"-overlay={overlay}", "-o", binary, "./bench/cmd/poll"],
                   cwd=ROOT, check=True)
    return binary


def command(binary, packets, key, workers, hz, game):
    return [binary, "buffered", str(workers), str(hz), str(game),
            SOURCES[key]["frames"], packets / (key + ".pata")]


def verify(binary, packets, key):
    packet = packets / (key + ".pata")
    assert hashlib.sha256(packet.read_bytes()).hexdigest() == SOURCES[key]["sha256"]
    for n in WORKERS:
        env = dict(os.environ, GOMAXPROCS=str(n))
        digest = subprocess.check_output(command(binary, packets, key, n, 0, 0), text=True, env=env)
        assert digest.strip() == DIGEST[key]


def trial(binary, packets, key, n, cpus, run):
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / "ticks.csv"
        cmd = ["taskset", "-c", cpus, *command(binary, packets, key, n, 60, 4)]
        env = dict(os.environ, PATA_TRACE=str(path), GOMAXPROCS=str(n))
        stats = subprocess.check_output(cmd, text=True, env=env)
        ticks = path.read_text().splitlines()
    return [key, f"hd{n}", n, n, cpus, 4, run, *stats.strip().split(","), " ".join(ticks)]


def replay(binary, packets, output):
    with ThreadPoolExecutor(4) as pool:
        jobs = [pool.submit(verify, binary, packets, key) for key in KEYS]
        for job in jobs:
            job.result()
    print("Packet and decoded hashes matched", flush=True)
    # Swap CPU assignments halfway through. Never share a physical core.
    for side, *cores in (("left", "0", "4,6", "8,10,12,14"),
                         ("right", "8", "12,14", "0,2,4,6")):
        for run in (1, 2):
            rows = []
            with ThreadPoolExecutor(len(WORKERS)) as pool:
                for key in (KEYS if run == 1 else reversed(KEYS)):
                    jobs = [pool.submit(trial, binary, packets, key, n, cpus, run)
                            for n, cpus in zip(WORKERS, cores, strict=True)]
                    rows.extend(job.result() for job in jobs)
            with gzip.open(output / f"{side}-{run}.csv.gz", "wt", newline="") as f:
                writer = csv.writer(f, lineterminator="\n")
                writer.writerow("id mode workers procs cpus game trial start_ns repeats first_two "
                                "late missed max_poll_ns max_wake_ns cpu_ns rss_kib ticks".split())
                writer.writerows(rows)
            print(side, run, len(rows), flush=True)


if __name__ == "__main__":
    packets, output = map(Path, sys.argv[1:])
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        replay(build(Path(tmp)), packets, output)
