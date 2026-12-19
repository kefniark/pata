"""Check raw hashes, reproduce pilot measurements and report paired HD savings."""

import argparse
import csv
import json
from pathlib import Path
from statistics import mean, median

from windows import HERE, ROOT, db, inputs, names, pilot
import analyze

FIELDS = ("Bytes", "SSE", "YSSE")


def score(key, record, pair):
    ref = db[key]
    if record["sha256"] != ref["SHA256"]:
        raise ValueError("input drift " + key)
    refs = ref["MPEG"] + record["hd_mpeg"]
    result = []
    for v in names:
        point = record["variants"][v]
        if key in pilot:
            old = pilot[key]
            if old["sha256"] != record["sha256"] or any(
                point[f] != old["variants"][v][f] for f in FIELDS
            ):
                raise ValueError("pilot drift " + key + " " + v)
        for b in (0, 2):
            if not analyze.interpolate([p for p in refs if p["B"] == b], point["SSE"]):
                raise ValueError(f"missing MPEG bracket {key} {v} B={b}")
        row = analyze.score(*pair, dict(ref, Pata=point, MPEG=refs))
        result.append(
            dict(
                variant=v,
                subset="pilot" if key in pilot else "additional",
                **row,
                encode_us=point["CPUus"],
                decode_us=point["DecodeUS"],
            )
        )
    return result


def groups(pairs):
    yield "all", pairs
    for field in ("subset", "height", "category"):
        for value in sorted({a[field] for a, b in pairs}):
            yield value, [(a, b) for a, b in pairs if a[field] == value]
    with (ROOT / "audit.csv").open() as f:
        motions = {r["id"]: float(r["motion"]) for r in csv.DictReader(f)}
    ordered = sorted(pairs, key=lambda pair: motions[pair[0]["id"]])
    for i in range(4):
        yield (
            "motion_Q" + str(i + 1),
            ordered[i * len(pairs) // 4 : (i + 1) * len(pairs) // 4],
        )


def summarize(group, pairs):
    left, right = zip(*pairs)

    def total(rows, key):
        return sum(r[key] for r in rows)

    def change(key):
        return round(100 * (total(right, key) / total(left, key) - 1), 4)

    def delta(key):
        return round(mean(b[key] - a[key] for a, b in pairs), 5)

    result = dict(group=group, clips=len(pairs), frames=total(left, "frames"))
    for v, rows in zip(names, (left, right)):
        result.update(
            {
                v + "_" + k: x
                for k, x in dict(
                    saving_pct=round(analyze.pooled(rows), 5),
                    median_pct=round(median(r["saving_pct"] for r in rows), 4),
                    wins=sum(r["saving_pct"] > 0 for r in rows),
                    saved20=sum(
                        r["pata_bytes"] <= 0.8 * r["mpeg1_est_bytes"] for r in rows
                    ),
                    gap20_bytes=round(
                        total(rows, "pata_bytes") - 0.8 * total(rows, "mpeg1_est_bytes")
                    ),
                    saved25=sum(r["saving_pct"] >= 25 for r in rows),
                    saved30=sum(r["saving_pct"] >= 30 for r in rows),
                    bytes=total(rows, "pata_bytes"),
                    mpeg_est_bytes=round(total(rows, "mpeg1_est_bytes")),
                    mean_db=round(mean(r["pata_psnr"] for r in rows), 5),
                    encode_s=round(total(rows, "encode_us") / 1e6, 3),
                ).items()
            }
        )
    return dict(
        **result,
        gain_pp=round(analyze.pooled(right) - analyze.pooled(left), 5),
        improved=sum(b["saving_pct"] > a["saving_pct"] for a, b in pairs),
        smaller=sum(b["pata_bytes"] < a["pata_bytes"] for a, b in pairs),
        bytes_change_pct=change("pata_bytes"),
        delta_db=delta("pata_psnr"),
        delta_y_db=delta("pata_y_psnr"),
        encode_change_pct=change("encode_us"),
    )


def sensitivity(pairs):
    def gain(sample):
        a, b = zip(*sample)
        return analyze.pooled(b) - analyze.pooled(a)

    creators = {a["creator"] for a, b in pairs}
    leave = [gain([(a, b) for a, b in pairs if a["creator"] != k]) for k in creators]
    print(
        "Creators",
        len(creators),
        "leave-one-out gain in points",
        round(min(leave), 4),
        round(max(leave), 4),
    )
    print(
        "Largest PSNR drops",
        sorted((round(b["pata_psnr"] - a["pata_psnr"], 5), a["id"]) for a, b in pairs)[
            :6
        ],
    )
    print(
        "Lowest gains",
        sorted(
            (round(b["saving_pct"] - a["saving_pct"], 5), a["id"]) for a, b in pairs
        )[:6],
    )


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("output", type=Path)
    args = ap.parse_args()
    windows = inputs()
    data = json.loads((HERE / "points.json").read_text())
    if set(data) != set(windows):
        raise ValueError("incomplete archive")
    pairs = [score(k, data[k], pair) for k, pair in windows.items()]
    summary = [summarize(g, p) for g, p in groups(pairs)]
    sensitivity(pairs)
    print("Additional MPEG points", sum(len(r["hd_mpeg"]) for r in data.values()))
    args.output.mkdir(parents=True, exist_ok=True)
    analyze.write(args.output / "scores.csv", [r for pair in pairs for r in pair])
    analyze.write(args.output / "summary.csv", summary)


if __name__ == "__main__":
    main()
