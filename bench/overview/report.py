"""Rebuild the Pata overview from the checked-in tables using only Python 3."""
import csv
import gzip
import json
import math
import random
from itertools import product
from pathlib import Path
from statistics import mean, median, quantiles
import sys

HERE = Path(__file__).resolve().parent
BENCH = HERE.parent


def read(name):
    with (HERE / name).open(encoding="utf8") as f:
        return list(csv.DictReader(f))


def review():
    creators = {r["id"]: r["creator"] for r in read("../ugc/manifest.csv")}
    groups = {}
    for r in read("../hd/review/scores.csv"):
        pair = groups.setdefault(creators[r["id"]], [0, 0])
        pair[0] += int(r["motion_bytes"])
        pair[1] += float(r["motion_ref"])

    def saving(items):
        return 100 * (1 - sum(a for a, _ in items) / sum(b for _, b in items))

    pairs = list(groups.values())
    rng = random.Random(421)
    values = [saving(rng.choices(pairs, k=len(pairs))) for _ in range(5000)]
    cuts = quantiles(values, n=40)
    print(f"Separate compression review, 183 videos · Creator bootstrap ({len(pairs)} groups)   {saving(pairs):.2f}%   "
          f"central 95% range {cuts[0]:.2f}–{cuts[-1]:.2f}%")


def interpolate_sizes(group, target):
    """Interpolate log bytes only between consecutive, measured settings."""
    sizes = []
    for a, b in zip(group, group[1:]):
        if int(b["q"]) != int(a["q"]) + 1:
            continue
        high, low = float(a["psnr_db"]), float(b["psnr_db"])
        if high >= target >= low:
            mix = (high - target) / (high - low)
            sizes.append(int(a["bytes"]) ** (1 - mix) * int(b["bytes"]) ** mix)
    return sizes


def check_matches(files):
    """Recalculate the byte estimates from the measured search points."""
    points = {}
    search = read("search.csv") + read("../hd/rdc/extra.csv") + read("hd-search.csv")
    for r in search:
        key = r["id"], r["variant"]
        group = points.setdefault(key, {})
        assert group.setdefault(r["q"], r) == r
    assert len(points) == 24 * 7
    for (key, c), f in files.items():
        if c == "pata":
            continue
        variants = [c + "b0", c + "b2"] if c.startswith("mpeg") else [c]
        target = float(files[key, "pata"]["psnr_db"])
        sizes = []
        for variant in variants:
            group = sorted(points[key, variant].values(), key=lambda r: int(r["q"]))
            if variant == f["variant"]:
                measured = points[key, variant][f["q"]]
                assert all(f[k] == measured[k] for k in ("bytes", "yuv_sse"))
            matches = interpolate_sizes(group, target)
            if c != "pfv":
                assert matches, (key, variant, target)
            sizes.extend(matches)
        assert abs(min(sizes, default=0) - float(f["matched_bytes"] or 0)) < 1


def load():
    hd = sum(int(r["decisions"]) for r in read("../hd/complexity.csv"))
    counts = {"pata": hd}
    for r in read("reference-complexity.csv"):
        key = r["group"]
        counts[key] = counts.get(key, 0) + int(r["decisions"])
    for c in ("mpeg1", "mpeg2"):
        counts[c] = counts["mpeg12"]
    files = {(r["id"], r["codec"]): r for r in read("files.csv")}
    check_matches(files)
    quality = {r["id"]: r for r in read("motion.csv")}
    # Playback and the paired decoder study use disjoint short and long
    # excerpts from the compression review. Replays never add source frames.
    review_ids = {r["id"] for r in read("../hd/review/scores.csv")}
    short = {r["id"] for r in read("../ugc/pilot.csv")}
    long = {r["id"] for r in read("../hd/rdc/longmotion.csv")}
    assert set(quality) == short == {k for k, _ in files}
    assert len(short) == len(long) == 24 and short.isdisjoint(long)
    assert short | long <= review_ids and len(review_ids) == 183
    check = set(product(("1", "2"), ("1", "2", "3")))
    memory = {}
    for r in read("memory.csv"):
        key = r["id"], r["codec"], int(r["workers"])
        assert key not in memory and int(r["delta_kib"]) > 0 and float(r["cold_ms"]) > 0
        memory[key] = r
    trials, encoded, decoded = {}, {}, {}
    with gzip.open(HERE / "frames.csv.gz", "rt") as f:
        for r in csv.DictReader(f):
            key = (r["id"], r["codec"])
            assert encoded.setdefault(key, r["sha256"]) == r["sha256"]
            assert key[1] == "vp9" or r["sha256"] == files[key]["sha256"]
            if key[1] == "pata":
                assert r["pixels"] and decoded.setdefault(key, r["pixels"]) == r["pixels"]
                assert quality[key[0]]["decode_sha256"] == r["pixels"]
            trials.setdefault((*key, int(r["workers"])), []).append(r)
    assert trials.keys() == memory.keys() and len(trials) == 24 * 12
    rows = []
    for (key, c, workers), runs in trials.items():
        assert len(runs) == 6 and {(r["trial"], r["replay"]) for r in runs} == check
        sides = {r["trial"]: r["side"] for r in runs}
        assert set(sides.values()) == {"0", "1"}
        assert all(r["side"] == sides[r["trial"]] for r in runs)
        f = files[key, c]
        size, raw = int(f["bytes"]), int(f["raw_bytes"])
        psnr = 10 * math.log10(255**2 * raw / int(f["yuv_sse"]))
        assert abs(psnr - float(f["psnr_db"])) < 1e-6
        passes = [list(map(int, r["frame_ns"].split())) for r in runs]
        frames, remainder = divmod(raw * 2, 3 * int(f["width"]) * int(f["height"]))
        assert remainder == 0 and frames == 30
        assert all(len(t) == frames and min(t) >= 0 for t in passes)
        times = [v for t in passes for v in t]
        timing = dict(frames=frames, replays=len(passes), frame_ns=times, wall_ms=mean(times)/1e6,
                      cpu_ms=sum(int(r["cpu_ns"]) for r in runs)/len(times)/1e6,
                      first_ms=median(t[0] for t in passes)/1e6,
                      cold_ms=float(memory[key, c, workers]["cold_ms"]),
                      delta_kib=int(memory[key, c, workers]["delta_kib"]))
        rows.append(dict(id=key, codec=c, workers=workers, height=int(f["height"]),
                         raw=raw, size=size, pata=int(files[key, "pata"]["bytes"]),
                         matched=float(f["matched_bytes"] or 0) if c != "pata" else 0, decisions=counts[c],
                         psnr=round(psnr, 6), vmaf=float(f["vmaf"]),
                         ssim=float(f["float_ssim"]), **timing))
    return rows


def summary(rows):
    for height in (0, 720, 1080):
        for c in ("pata", "mpeg1", "mpeg2", "pfv", "h264", "vp9"):
            for n in (1, 2, 4):
                group = [r for r in rows if r["codec"] == c and r["workers"] == n
                         and (not height or height == r["height"])]
                if not group:
                    continue
                matched = [r for r in group if r["matched"]]
                savings = ""
                if matched:
                    savings = round(100 * (1 - sum(r["pata"] for r in matched)
                                           / sum(r["matched"] for r in matched)), 3)
                size = sum(r["size"] for r in group)
                raw = sum(r["raw"] for r in group)
                fields = ("psnr", "vmaf", "ssim", "wall_ms", "cpu_ms")
                avg = {k: round(mean(r[k] for r in group), 5) for k in fields}
                times = sorted(t for r in group for t in r["frame_ns"])
                yield dict(height=height or "all", codec=c, workers=n, clips=len(group),
                           bytes=size, raw_pct=round(100 * size / raw, 4),
                           matched=len(matched), pata_saving_pct=savings,
                           wins=sum(r["pata"] < r["matched"] for r in matched),
                           decisions=group[0]["decisions"], **avg,
                           cpu_pct_at_60=round(6 * avg["cpu_ms"], 2),
                           memory_mib=round(mean(r["delta_kib"] for r in group) / 1024, 3),
                           first_ms=round(median(r["first_ms"] for r in group), 3),
                           cold_ms=round(median(r["cold_ms"] for r in group), 3),
                           p99_ms=round(times[(99 * len(times) - 1) // 100]/1e6, 5),
                           over_10ms=sum(t > 10_000_000 for t in times),
                           samples=len(times), dataset="codec_comparison",
                           source_frames=sum(r["frames"] for r in group),
                           replays=group[0]["replays"])


def playback():
    """Validate the 1080p game traces separately from the software decoder trials."""
    sys.path.insert(0, str(BENCH / "hd/startup"))
    from deadlines import report as deadlines

    counts = deadlines.frames()
    groups = {n: [] for n in (1, 2, 4)}
    for side, trial in product(("left", "right"), (1, 2)):
        expected = set(product(counts, groups))
        with gzip.open(HERE / "buffered" / f"{side}-{trial}.csv.gz", "rt") as f:
            for r in csv.DictReader(f):
                n = int(r["workers"])
                expected.remove((r["id"], n))
                assert r["mode"] == f"hd{n}" and int(r["procs"]) == n
                assert int(r["trial"]) == trial and r["game"] == "4"
                groups[n].append(r)
        assert not expected
    for n, rows in groups.items():
        print(f"Buffered Pata 1080p60, {n} workers")
        yield deadlines.summarize(rows, counts, True)


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("Validation requires Python assertions")
    review()
    rows = load()
    table = list(summary(rows))
    with (HERE / "summary.csv").open("w", newline="") as output:
        writer = csv.DictWriter(output, fieldnames=table[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(table)
    game = list(playback())
    with (HERE / "buffered.csv").open("w", newline="") as output:
        writer = csv.DictWriter(output, fieldnames=game[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(game)
    path = Path(sys.argv[1]) if len(sys.argv) > 1 else BENCH / "runs/overview.html"
    path.parent.mkdir(exist_ok=True, parents=True)
    template = (HERE / "report.html.in").read_text(encoding="utf8")
    template = template.replace("__GAME__", json.dumps(game))
    path.write_text(template.replace("__ROWS__", json.dumps(rows)), encoding="utf8")
