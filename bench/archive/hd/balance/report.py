"""Summarize the paired measurements with equal weight per clip."""
import csv
from collections import defaultdict
from pathlib import Path
from statistics import mean, median

HERE = Path(__file__).resolve().parent


def read(name):
    with (HERE / name).open(encoding="utf8") as f:
        return list(csv.DictReader(f))


def report():
    clips = read("clips.csv")
    trials = defaultdict(list)
    for row in read("trials.csv"):
        key = row["id"], int(row["workers"]), row["variant"]
        trials[key].append(row)

    def value(k, workers, variant, field):
        runs = trials[k, workers, variant]
        assert sorted(r["trial"] for r in runs) == ["1", "2"]
        return mean(float(r[field]) for r in runs)

    for sample, workers in (("pilot", (1, 2, 4)), ("additional", (4,))):
        group = [r for r in clips if r["sample"] == sample]
        assert len(group) == 24
        a, b, ref = (sum(float(r[field]) for r in group)
                     for field in ("fixed", "balanced", "mpeg1_est_bytes"))
        print(f"{sample}   {sum(int(r['frames']) for r in group)} frames   "
              f"{a:.0f} -> {b:.0f} bytes ({100*(b/a-1):+.3f}%)   "
              f"MPEG-1 savings {100*(1-a/ref):.3f}% -> {100*(1-b/ref):.3f}%")
        for n in workers:
            unit = "worker" if n == 1 else "workers"
            for height in ("all", "720", "1080"):
                ids = [r["id"] for r in group if height in ("all", r["height"])]
                old, new = ([value(k, n, v, "wall_ms") for k in ids]
                            for v in ("fixed", "balanced"))
                cpu = [mean(value(k, n, v, "cpu_ms") for k in ids)
                       for v in ("fixed", "balanced")]
                changes = [100*(1-y/x) for x, y in zip(old, new)]
                print(f"  {n} {unit} {height:>4}   "
                      f"wall {mean(old):.4f} -> {mean(new):.4f} ms   "
                      f"saved {100*(1-mean(new)/mean(old)):+.2f}%   "
                      f"median {median(changes):+.2f}%   "
                      f"wins {sum(x > 0 for x in changes)}/{len(ids)}   "
                      f"CPU {cpu[0]:.4f} -> {cpu[1]:.4f} ms")
                if height == "all" and n == 4:
                    i = max(range(len(ids)), key=lambda j: old[j]-new[j])
                    saving = 100*(1-(sum(new)-new[i])/(sum(old)-old[i]))
                    print(f"  Without largest absolute win ({ids[i]})   {saving:+.2f}%")
    for variant in ("fixed", "balanced"):
        enc = [r for r in read("encoder.csv") if r["variant"] == variant]
        assert len(enc) == 48
        cpu = sum(float(r["cpu_seconds"]) for r in enc)/2
        peaks = [int(r["max_rss_kib"])/1024 for r in enc]
        print(f"encoder {variant}   {cpu:.2f} CPU seconds   "
              f"mean peak {mean(peaks):.2f} MiB   max {max(peaks):.2f} MiB")
    counts = read("complexity.csv")
    for field in ("decisions", "body_tokens"):
        print(field, sum(int(r[field]) for r in counts))


if __name__ == "__main__":
    report()
