"""Recompute single-worker results and nonzero coefficient counts."""
import csv
from pathlib import Path
from statistics import mean

HERE = Path(__file__).resolve().parent


def read(path):
    with (HERE/path).open() as f:
        return list(csv.DictReader(f))


def workload(label, rows):
    def total(field):
        return sum(int(r[field]) for r in rows)

    def all_bins(field):
        return sum(total(b+"_"+field) for b in ("one", "few", "mid", "many"))

    n = all_bins("tokens")
    dense = total("many_tokens") + total("mid_tokens")
    print(label, len(rows), "clips", total("frames"), "frames", n, "tokens",
          f"{100*dense/n:.2f}% in blocks with at least 8 tokens")
    for prefix, field in (("run", "gaps"), ("level", "large")):
        lengths = sum(total(prefix+str(i)) for i in range(1, 16))
        assert lengths == all_bins(field)
        print(prefix, lengths, f"{100*total(prefix+'1')/lengths:.2f}% in first interval")


def report():
    clips = {r["id"]: r for r in read("../balance/clips.csv") if r["sample"] == "pilot"}
    large = sorted(clips, key=lambda k: -int(clips[k]["fixed"]))[:6]
    counts = read("counts.csv")
    pilot = [r for r in counts if r["set"] == "pilot"]
    review = [r for r in counts if r["set"] == "review"]
    assert len(review) == 183 and len(pilot) == 24
    workload("full motion review", review)
    workload("largest six control packets", [r for r in pilot if r["id"] in large])
    workload("other control packets", [r for r in pilot if r["id"] not in large])
    screen = read("screen.csv")
    for name in sorted({r["variant"] for r in screen}):
        cpu = mean(float(r["cpu_ms"]) for r in screen if r["variant"] == name)
        baseline = mean(float(r["cpu_ms"]) for r in screen if r["variant"] == "hd")
        print("screen", name, f"{100*(1-cpu/baseline):+.2f}% saved")
    data = read("timing.csv")
    assert len(data) == 24*3*3
    runs = {}
    sizes = {}
    for r in data:
        k, v, i = r["id"], r["variant"], int(r["trial"])
        assert r["yuv_sha256"] == clips[k]["yuv_sha256"]
        assert sizes.setdefault((k, v), int(r["bytes"])) == int(r["bytes"])
        runs[k, v, i] = float(r["cpu_ms"])
    for name in ("hd", "borrow", "split"):
        print(name, sum(sizes[k, name] for k in clips), "bytes")
        for keys in (clips, large, [k for k in clips if k not in large]):
            def cpu(k, v):
                return mean(runs[k, v, i] for i in (1, 2, 3))

            a, b = [mean(cpu(k, v) for k in keys) for v in ("hd", name)]
            wins = sum(cpu(k, name) < cpu(k, "hd") for k in keys)
            rounds = [100*(1-sum(runs[k, name, i] for k in keys)/sum(runs[k, "hd", i] for k in keys))
                      for i in (1, 2, 3)]
            print(len(keys), f"{a:.4f} -> {b:.4f} ms, saved {100*(1-b/a):.2f}%, {wins} faster",
                  [round(x, 2) for x in rounds])


if __name__ == "__main__":
    report()
