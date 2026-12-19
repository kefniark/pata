"""Regenerate the complete restart and motion quality study from squared errors."""

import argparse
import csv
import json
from itertools import accumulate
from math import log10
from pathlib import Path
from statistics import mean, median

from study import (
    HERE,
    NAMES,
    PILOT_ONLY,
    variants_for,
    PILOT,
    analyze,
    bank,
    db,
    original,
    verify,
    windows,
)

PAIRS = {
    "motion": ("hd", "fixed"),
    "restarts": ("fixed", "combined"),
    "total": ("hd", "combined"),
    "directions": ("fixed", "fixed_directions"),
    "candidate": ("hd", "fixed_directions"),
    "satd": ("fixed", "fixed_satd"),
}


def score(k, record, name, *, hold_mpeg=False):
    x = record["variants"][name]
    ref = db[k]
    adaptive = (
        name == "combined"
        and not hold_mpeg
        and record["lengths"] != original(ref["Frames"])
    )
    points = bank(k, adaptive) + record["extra"]["combined" if adaptive else "hd"]
    for b in (0, 2):
        if not analyze.interpolate([p for p in points if p["B"] == b], x["SSE"]):
            raise ValueError(("missing reference", k, name, b))
    row = analyze.score(*windows[k], dict(ref, Pata=x, MPEG=points))
    return dict(
        variant=name,
        **{
            f: row[f]
            for f in (
                "id",
                "category",
                "height",
                "frames",
                "pata_bytes",
                "pata_psnr",
                "pata_y_psnr",
                "mpeg1_est_bytes",
                "saving_pct",
                "b",
                "q_low",
                "q_high",
            )
        },
        luma_ssim=round(mean(f[2] for f in x["Quality"]) / 1e6, 8),
        encode_us=x["CPUus"],
    )


def delta(a, b):
    return 10 * log10(a / b)


def trace(a, b):
    return [(delta(x[0], y[0]), (y[2] - x[2]) / 1e6) for x, y in zip(a, b, strict=True)]


def worst_span(a, b, n=15):
    u = list(accumulate((f[0] for f in a), initial=0))
    v = list(accumulate((f[0] for f in b), initial=0))
    return min(
        (delta(u[i + n] - u[i], v[i + n] - v[i]), i) for i in range(len(a) - n + 1)
    )


def steps(lengths):
    """Quantization in display order from Decoder.plan at q26."""
    result = []
    for n in lengths:
        group = [29] * n
        group[0] = 18
        for a in range(0, n - 1, 4):
            b = min(n - 1, a + 4)
            group[b] = 21
            m = (a + b) // 2
            if m > a:
                group[m] = 26
        result.extend(group)
    return result


def transition_table(data):
    buckets = {}
    for k, r in data.items():
        a, b = [r["variants"][v]["Quality"] for v in PAIRS["restarts"]]
        for s, t, (d, sim) in zip(
            steps(original(len(a))), steps(r["lengths"]), trace(a, b), strict=True
        ):
            buckets.setdefault((s, t), []).append((d, sim))
    return [
        dict(
            old_step=s,
            new_step=t,
            frames=len(g),
            mean_db=round(mean(d for d, _ in g), 5),
            mean_ssim=round(mean(sim for _, sim in g), 7),
            losses_1db=sum(d <= -1 for d, _ in g),
            gains_1db=sum(d >= 1 for d, _ in g),
        )
        for (s, t), g in sorted(buckets.items())
    ]


def low_quality_errors(frames):
    # Compare each output's own highest-error tenth, rounding the count up.
    count = (len(frames) + 9) // 10
    return sum(sorted(f[0] for f in frames)[-count:])


def compare(k, record, pair, rows, variants=None):
    left, right = variants or PAIRS[pair]
    a, b = rows[left], rows[right]
    x, y = record["variants"][left], record["variants"][right]
    s, t = x["Quality"], y["Quality"]
    frames = trace(s, t)
    worst, index = min((d, i) for i, (d, sim) in enumerate(frames))
    span, start = worst_span(s, t)
    return dict(
        id=k,
        comparison=pair,
        category=a["category"],
        height=a["height"],
        frames=len(s),
        pilot=int(k in PILOT),
        changed=int(record["lengths"] != original(len(s))),
        adaptive_lengths="/".join(map(str, record["lengths"])),
        bytes_saved=a["pata_bytes"] - b["pata_bytes"],
        gain_pp=round(b["saving_pct"] - a["saving_pct"], 5),
        delta_db=round(delta(x["SSE"], y["SSE"]), 6),
        delta_y_db=round(delta(x["YSSE"], y["YSSE"]), 6),
        delta_ssim=round(b["luma_ssim"] - a["luma_ssim"], 8),
        worst_db=round(worst, 5),
        worst_frame=index,
        worst_15_db=round(span, 5),
        start_15=start,
        frames_losing_1db=sum(d <= -1 for d, _ in frames),
        frames_gaining_1db=sum(d >= 1 for d, _ in frames),
        worst_tenth_db=round(delta(low_quality_errors(s), low_quality_errors(t)), 6),
        worst_frame_ssim=round(frames[index][1], 6),
    )


def groups(data):
    yield "all", list(data)
    yield "pilot", [k for k in data if k in PILOT]
    yield "additional", [k for k in data if k not in PILOT]
    yield (
        "changed",
        [k for k in data if data[k]["lengths"] != original(db[k]["Frames"])],
    )
    with (HERE.parents[2] / "ugc/audit.csv").open() as f:
        motion = {x["id"]: float(x["motion"]) for x in csv.DictReader(f)}
    order = sorted(data, key=motion.get)
    for i in range(4):
        yield (
            "motion_Q" + str(i + 1),
            order[i * len(order) // 4 : (i + 1) * len(order) // 4],
        )
    for field in ("height", "category"):
        value = {k: windows[k][int(field == "height")][field] for k in data}
        for label in sorted(set(value.values())):
            yield str(label), [k for k in data if value[k] == label]


def summarize(group, rows):
    return dict(
        group=group,
        variant=rows[0]["variant"],
        clips=len(rows),
        frames=sum(x["frames"] for x in rows),
        saving_pct=round(analyze.pooled(rows), 6),
        median_saving_pct=round(median(x["saving_pct"] for x in rows), 5),
        mean_psnr=round(mean(x["pata_psnr"] for x in rows), 6),
        mean_y_psnr=round(mean(x["pata_y_psnr"] for x in rows), 6),
        mean_ssim=round(mean(x["luma_ssim"] for x in rows), 8),
        pata_bytes=sum(x["pata_bytes"] for x in rows),
        mpeg1_est_bytes=round(sum(x["mpeg1_est_bytes"] for x in rows)),
        wins=sum(x["saving_pct"] > 0 for x in rows),
        saved20=sum(x["saving_pct"] >= 20 for x in rows),
        encode_s=round(sum(x["encode_us"] for x in rows) / 1e6, 4),
    )


def distribution(group, rows):
    ds = [r["delta_db"] for r in rows]
    return dict(
        group=group,
        comparison=rows[0]["comparison"],
        clips=len(ds),
        mean_db=round(mean(ds), 6),
        median_db=round(median(ds), 6),
        worst_db=min(ds),
        best_db=max(ds),
        loss_0_1=sum(x <= -0.1 for x in ds),
        loss_0_2=sum(x <= -0.2 for x in ds),
        loss_0_4=sum(x <= -0.4 for x in ds),
        gain_0_1=sum(x >= 0.1 for x in ds),
        gain_0_2=sum(x >= 0.2 for x in ds),
        gain_0_4=sum(x >= 0.4 for x in ds),
        ssim_down_with_loss_0_1=sum(
            x["delta_db"] <= -0.1 and x["delta_ssim"] < 0 for x in rows
        ),
        mean_worst_tenth_db=round(mean(x["worst_tenth_db"] for x in rows), 6),
        worst_tenth_loss_0_1=sum(x["worst_tenth_db"] <= -0.1 for x in rows),
        worst_tenth_gain_0_1=sum(x["worst_tenth_db"] >= 0.1 for x in rows),
        span_loss_0_5=sum(x["worst_15_db"] <= -0.5 for x in rows),
        frame_loss_1=sum(x["frames_losing_1db"] > 0 for x in rows),
        frames_losing_1db=sum(x["frames_losing_1db"] for x in rows),
        frames_gaining_1db=sum(x["frames_gaining_1db"] for x in rows),
        smaller=sum(x["bytes_saved"] > 0 for x in rows),
        improved=sum(x["gain_pp"] > 0 for x in rows),
    )


def report(data, out, html=None):
    if set(data) != set(db):
        raise ValueError("incomplete review")
    for k, r in data.items():
        verify(k, r)
    rows = {k: {v: score(k, r, v) for v in variants_for(k)} for k, r in data.items()}
    fixed_mpeg = [score(k, r, "combined", hold_mpeg=True) for k, r in data.items()]
    changes = {
        p: {
            k: compare(k, r, p, rows[k])
            for k, r in data.items()
            if PAIRS[p][1] in rows[k]
        }
        for p in PAIRS
    }
    totals = []
    counts = []
    subsets = dict(groups(data))
    for name, keys in subsets.items():
        names = NAMES + PILOT_ONLY if name == "pilot" else NAMES
        totals.extend(summarize(name, [rows[k][v] for k in keys]) for v in names)
        counts.extend(
            distribution(name, [changes[p][k] for k in keys])
            for p in PAIRS
            if PAIRS[p][1] in names
        )
    out.mkdir(parents=True, exist_ok=True)
    analyze.write(out / "scores.csv", [x for r in rows.values() for x in r.values()])
    analyze.write(
        out / "changes.csv",
        [
            x
            for p in changes.values()
            for x in sorted(p.values(), key=lambda v: v["delta_db"])
        ],
    )
    analyze.write(out / "summary.csv", totals)
    analyze.write(out / "steps.csv", transition_table(data))
    analyze.write(out / "distribution.csv", counts)
    analyze.write(out / "fixed_mpeg.csv", fixed_mpeg)
    if html:
        charts = {}
        for p, (a, b) in PAIRS.items():
            charts[p] = {}
            for k in changes[p]:
                r = data[k]
                x, y = r["variants"][a], r["variants"][b]
                charts[p][k] = [
                    [round(d, 4), round(s, 6)]
                    for d, s in trace(x["Quality"], y["Quality"])
                ]
        payload = json.dumps(
            dict(
                changes=changes,
                charts=charts,
                subsets=subsets,
                totals=totals,
                quantizers={
                    k: [steps(original(db[k]["Frames"])), steps(r["lengths"])]
                    for k, r in data.items()
                },
            ),
            separators=(",", ":"),
        ).replace("<", "\\u003c")
        html.parent.mkdir(parents=True, exist_ok=True)
        html.write_text(
            (HERE / "report.html.in").read_text().replace("__DATA__", payload)
        )


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("output", type=Path)
    ap.add_argument("--html", type=Path)
    args = ap.parse_args()
    data = json.loads((HERE / "points.json").read_text())
    report(data, args.output, args.html)


if __name__ == "__main__":
    main()
