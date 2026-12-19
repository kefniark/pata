"""Recompute the HD motion review from integer errors and measured rate curves."""
import csv
import json
import math
import random
from pathlib import Path
from statistics import mean, median, quantiles
import sys

HERE = Path(__file__).resolve().parent
BENCH = HERE.parents[1]
sys.path.insert(0, str(BENCH / "ugc"))
import analyze
from fetch import rows
from plan import plans

archive = BENCH / "archive"
db = json.loads((archive / "hd/full/points.json").read_text())
control = json.loads((archive / "anchor/full/points.json").read_text())
prior = json.loads((archive / "ideas/scale/refine/points.json").read_text())
previous = json.loads((archive / "ideas/quality/points.json").read_text())


def read(path):
    with path.open(encoding="utf8") as f:
        return list(csv.DictReader(f))


def selection():
    windows = {}
    frozen = read(BENCH / "ugc/windows.csv")
    for src, window, saved in zip(rows(), plans(), frozen, strict=True):
        if {k: str(v) for k, v in window.items()} != saved or src["id"] != window["id"]:
            raise ValueError("window drift")
        if window["split"] == "review" and not window["excluded"]:
            windows[src["id"]] = (src, window)
    if windows.keys() != db.keys():
        raise ValueError("review drift")
    return windows


windows = selection()


def ratio(a, b):
    return 10 * math.log10(max(1, a) / max(1, b))


def score(k, data):
    src, window = windows[k]
    n = db[k]["Frames"]
    assert src["split"] == "review" and int(window["frames"]) == n
    assert db[k]["SHA256"] == control[k]["sha256"] == prior[k]["sha256"] == data["sha256"]
    history = db[k]["MPEG"] + control[k]["hd_mpeg"] + previous[k]["extra"]["hd"] + prior[k]["mpeg"]
    old = prior[k]["variants"]["finalists"]
    new = data["quality"]
    assert len(new) == len(old["Quality"]) == n
    assert all(0 <= y <= s and abs(q) <= 1000000 for s, y, q in new)
    sse = sum(x[0] for x in new)
    points = history + data["added"]
    for b in (0, 2):
        assert analyze.interpolate([p for p in points if p["B"] == b], sse)
    ref, bf, lo, hi = analyze.interpolate(points, sse)
    base = analyze.interpolate(history, old["SSE"])[0]
    diffs = [ratio(x[0], y[0]) for x, y in zip(old["Quality"], new)]
    spans = [ratio(sum(x[0] for x in old["Quality"][i:i+15]), sum(x[0] for x in new[i:i+15]))
             for i in range(n-14)]
    sim = mean(x[2] for x in new)/1e6
    return dict(id=k, category=src["category"], height=int(window["height"]), frames=n,
                hd_bytes=old["Bytes"], motion_bytes=data["bytes"], hd_ref=round(base, 5),
                motion_ref=round(ref, 5), b=bf, low_q=lo, high_q=hi,
                hd_saving=round(100*(1-old["Bytes"]/base), 5),
                saving=round(100*(1-data["bytes"]/ref), 5),
                psnr=round(ratio(65025*db[k]["Width"]*db[k]["Height"]*n*3//2, sse), 6),
                delta_db=round(ratio(old["SSE"], sse), 7),
                delta_y_db=round(ratio(old["YSSE"], sum(x[1] for x in new)), 7),
                delta_ssim=round(sim-mean(x[2] for x in old["Quality"])/1e6, 9),
                worst_db=round(min(diffs), 6), frame=diffs.index(min(diffs)),
                worst15_db=round(min(spans), 6), loss_05=sum(v < -.5 for v in diffs),
                loss_1=sum(v < -1 for v in diffs))


def saving(rows, old=False):
    size, ref = ("hd_bytes", "hd_ref") if old else ("motion_bytes", "motion_ref")
    return 100*(1-sum(r[size] for r in rows)/sum(r[ref] for r in rows))


def summarize(label, rows):
    print(f"{label:<19} {len(rows):3}  {saving(rows, True):7.3f}% -> {saving(rows):7.3f}%   "
          f"median {median(r['saving'] for r in rows):7.3f}%   "
          f"PSNR change {mean(r['delta_db'] for r in rows):+.4f} dB")


def main():
    data = json.loads((HERE/"points.json").read_text())
    assert set(data) == set(prior) and len(data) == 183
    rows = [score(k, data[k]) for k in sorted(data)]
    assert sum(r["frames"] for r in rows) == 16214
    if len(sys.argv) > 1:
        with Path(sys.argv[1]).open("w", encoding="utf8") as f:
            writer = csv.DictWriter(f, rows[0], lineterminator="\n")
            writer.writeheader()
            writer.writerows(rows)
    for f in ("hd_bytes", "motion_bytes", "hd_ref", "motion_ref", "loss_05", "loss_1"):
        print(f, round(sum(r[f] for r in rows)))
    summarize("all", rows)
    for field in ("height", "category"):
        for v in sorted({r[field] for r in rows}):
            summarize(str(v), [r for r in rows if r[field] == v])
    for field in ("delta_db", "delta_ssim", "worst_db", "worst15_db"):
        worst = min(rows, key=lambda r: r[field])
        print(field, "mean", round(mean(r[field] for r in rows), 7), "worst", worst[field], worst["id"])
    print("clips losing >0.1 dB", sum(r["delta_db"] < -.1 for r in rows))
    print("clips winning on size", sum(r["saving"] > 0 for r in rows),
          "saving at least 20%", sum(r["saving"] >= 20 for r in rows))
    drops = [saving(rows[:i]+rows[i+1:]) for i in range(len(rows))]
    print("leave one out", round(min(drops), 4), round(max(drops), 4))
    creators = {}
    for r in rows:
        key = windows[r["id"]][0]["creator"]
        creators.setdefault(key, []).append(r)
    rng = random.Random(421)
    values = []
    for _ in range(5000):
        sample = rng.choices(list(creators.values()), k=len(creators))
        values.append(saving([r for group in sample for r in group]))
    q = quantiles(values, n=40)
    print("creator bootstrap", len(creators), round(q[0], 2), round(q[-1], 2))
    checks = read(HERE / "perceptual.csv")
    expected = {r["id"] for r in rows if r["delta_db"] <= -.1 or r["worst_db"] <= -.5
                or r["delta_ssim"] <= -.001}
    assert {r["id"] for r in checks} == expected
    for k in sorted({r["id"] for r in checks}):
        clips = [r for r in checks if r["id"] == k]
        assert len(clips) == db[k]["Frames"]
        print(k, "VMAF change", round(mean(float(r["motion_vmaf"])-float(r["base_vmaf"]) for r in clips), 4))


if __name__ == "__main__":
    main()
