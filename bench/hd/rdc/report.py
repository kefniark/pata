"""Recalculate the one-worker comparisons from the frozen tables."""
import csv
import math
from pathlib import Path
from statistics import mean

HERE = Path(__file__).resolve().parent


def read(name):
    with (HERE / name).open() as f:
        return list(csv.DictReader(f))


def interpolate(points):
    # Match each clip at the original Pata YUV SSE. Never extrapolate.
    points = sorted(points, key=lambda p: p["db_change"])
    for a, b in zip(points, points[1:]):
        if a["db_change"] <= 0 <= b["db_change"]:
            weight = -a["db_change"] / (b["db_change"] - a["db_change"])
            out = {k: (1-weight)*a[k] + weight*b[k] for k in a}
            out["bytes"] = a["bytes"]**(1-weight) * b["bytes"]**weight
            return out
    return None


def load():
    files = {(r["id"], r["codec"]): r for r in read("control.csv")}
    trials = {(r["id"], r["variant"], int(r["trial"])): r for r in read("trials.csv")}
    assert len(trials) == 24*8*2
    data = {}
    for r in read("clips.csv"):
        k, name = r["id"], r["variant"]
        if name == "light":
            continue
        v = files[k, "pata"]
        if name == "pkt":
            assert r["sha256"] == v["sha256"] and r["bytes"] == v["bytes"]
        db = 10*math.log10(int(v["yuv_sse"])/int(r["sse"]))
        assert abs(db - float(r["db_change"])) < 1e-7
        if name in ("pkt", "literal"):
            assert db == 0
        clip = {f: float(x) for f, x in r.items() if f not in ("id", "variant", "sha256")}
        for i in (1, 2):
            clip[f"cpu{i}"] = float(trials[k, name, i]["cpu_ms"])
        clip["cpu"] = mean((clip["cpu1"], clip["cpu2"]))
        clip["mpeg"] = float(files[k, "mpeg1"]["matched_bytes"])
        data.setdefault(name, {})[k] = clip
    assert len(data) == 8 and all(len(g) == 24 for g in data.values())
    for name, series in (("cost-fit", ["tax", "middle", "rebate"]),
                         ("motion-fit", ["motion", "restore"])):
        matched = {}
        for k in data["pkt"]:
            point = interpolate([data[v][k] for v in series])
            if point:
                matched[k] = point
        data[name] = matched
    return data


def report(data):
    print("variant       N    bytes    dB   CPU ms  saved%   run1   run2  wins   render%  blend%    AC%  coeff%")
    for name, group in data.items():
        base = data["pkt"]

        def delta(field):
            return 100*(sum(v[field] for v in group.values()) / sum(base[k][field] for k in group) - 1)

        wins = sum(r["cpu"] < base[k]["cpu"] for k, r in group.items())
        print(f"{name:<12} {len(group):2} {delta('bytes'):+7.3f} {mean(r['db_change'] for r in group.values()):+6.3f}"
              f" {mean(r['cpu'] for r in group.values()):7.4f} {-delta('cpu'):7.2f} {-delta('cpu1'):6.2f}"
              f" {-delta('cpu2'):6.2f} {wins:5} {delta('rendered'):8.2f} {delta('blended'):7.2f}"
              f" {delta('ac'):6.2f} {delta('coefficients'):7.2f}")
    for name in ("pkt", "cost-fit", "literal"):
        rows = data[name].values()
        print(name, "pilot MPEG-1 savings %.3f%%" %
              (100*(1 - sum(r["bytes"] for r in rows) / sum(r["mpeg"] for r in rows))))


def mpeg_points():
    points = {}
    for r in read("../../overview/search.csv") + read("extra.csv"):
        key = r["id"], r["variant"]
        q = int(r["q"])
        p = float(r["psnr_db"]), int(r["bytes"]), int(r["yuv_sse"])
        assert points.setdefault(key, {}).setdefault(q, p) == p
    return points


def matched(points, k, target):
    sizes = []
    for mode in ("mpeg1b0", "mpeg1b2"):
        curve = points[k, mode]
        options = []
        for q, (hi, a, _) in curve.items():
            if q+1 in curve:
                lo, b, _ = curve[q+1]
                if hi >= target >= lo:
                    w = (hi-target)/(hi-lo)
                    options.append(a**(1-w)*b**w)
        assert options, (k, mode, target)
        sizes.append(min(options))
    return min(sizes)


def paired():
    streams = {(r["id"], r["variant"]): r for r in read("clips.csv")}
    points = mpeg_points()
    pilot = {r["id"]: r for r in read("control.csv") if r["codec"] == "pata"}
    ids = sorted(pilot, key=lambda k: -int(pilot[k]["bytes"]))
    for name in ("pkt", "neighbors", "motion", "light"):
        files = [streams[k, name] for k in ids]
        size = sum(int(f["bytes"]) for f in files)
        db = [10*math.log10(int(pilot[f["id"]]["yuv_sse"])/int(f["sse"])) for f in files]
        mpeg = sum(matched(points, k, float(pilot[k]["psnr_db"])+d) for k, d in zip(ids, db))
        print(name, size, f"PSNR change {mean(db):+.4f} dB, range {min(db):+.4f} to {max(db):+.4f},"
              f" MPEG-1 {mpeg:.0f} bytes, saving {100*(1-size/mpeg):.4f}%")

    for name in ("motion", "light"):
        compare_times(ids, name+"-paired.csv", "pkt", name)


def compare_times(ids, filename, baseline, name):
    trials = {(r["id"], r["variant"], int(r["trial"])): float(r["cpu_ms"])
              for r in read(filename)}
    assert len(trials) == 96

    def cpu(k, v):
        return mean(trials[k, v, i] for i in (1, 2))

    for trial in (1, 2):
        a, b = [mean(trials[k, v, trial] for k in ids) for v in (baseline, name)]
        print(name, "trial", trial, f"saved {100*(1-b/a):.2f}%")

    for label, keys in (("all", ids), ("largest", ids[:6]), ("rest", ids[6:]),
                        ("720p", [k for k in ids if "720P" in k]),
                        ("1080p", [k for k in ids if "1080P" in k]),
                        ("gaming", [k for k in ids if "Gaming" in k])):
        a, b = [mean(cpu(k, v) for k in keys) for v in (baseline, name)]
        wins = sum(cpu(k, name) < cpu(k, baseline) for k in keys)
        print(name, label, f"{a:.4f} -> {b:.4f} ms, saved {100*(1-b/a):.2f}%, {wins}/{len(keys)} faster")


def longer():
    base = {r["id"]: r for r in read("../../archive/hd/balance/clips.csv") if r["sample"] == "additional"}
    test = {r["id"]: r for r in read("longmotion.csv")}
    assert len(test) == 24 and test.keys() == base.keys()
    curves = {}
    for r in read("curves.csv"):
        g = curves.setdefault((r["id"], "mpeg1b"+r["b"]), {})
        q = int(r["q"])
        point = -10*math.log10(int(r["sse"])), int(r["size"]), int(r["sse"])
        assert g.setdefault(q, point) == point

    for k in base:
        for v, field in ((base, "yuv_sse"), (test, "sse")):
            target = -10*math.log10(int(v[k][field]))
            assert abs(matched(curves, k, target)-float(v[k]["mpeg1_est_bytes"])) < .01

    for v, field in ((base, "fixed"), (test, "bytes")):
        size = sum(int(r[field]) for r in v.values())
        mpeg = sum(float(r["mpeg1_est_bytes"]) for r in v.values())
        print(field, size, f"MPEG-1 {mpeg:.0f} bytes, saving {100*(1-size/mpeg):.4f}%")
    db = [10*math.log10(int(base[k]["yuv_sse"])/int(test[k]["sse"])) for k in test]
    print("Longer PSNR", mean(db), min(db), max(db))
    ids = sorted(base, key=lambda k: -int(base[k]["fixed"]))
    compare_times(ids, "motion-long.csv", "fixed", "motion")


def quality():
    frames = read("frames.csv")
    fixed = {r["id"]: int(r["yuv_sse"]) for r in read("../../archive/hd/balance/clips.csv")}
    motion = {r["id"]: int(r["sse"]) for r in read("clips.csv") if r["variant"] == "motion"}
    motion.update({r["id"]: int(r["sse"]) for r in read("longmotion.csv")})
    assert len(motion) == len(fixed) == 48 and len(frames) == 2652
    for k in fixed:
        rows = [r for r in frames if r["id"] == k]
        assert sum(int(r["base_sse"]) for r in rows) == fixed[k]
        assert sum(int(r["motion_sse"]) for r in rows) == motion[k]
    scores = [10*math.log10(max(1, int(r["base_sse"]))/max(1, int(r["motion_sse"]))) for r in frames]
    losses = [r["id"] for x, r in zip(scores, frames) if x < -.5]
    print("Losses by video", {k: losses.count(k) for k in sorted(set(losses))})
    print("Motion frame PSNR, worst change", min(scores), "frames losing >0.5 dB", sum(x < -.5 for x in scores))


if __name__ == "__main__":
    report(load())
    paired()
    longer()
    quality()
