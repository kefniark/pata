"""Verify the archived one-pass measurements and reproduce the comparison."""

import collections
import csv
import hashlib
import json
import math
from pathlib import Path
import statistics
import sys

HERE = Path(__file__).resolve().parent
UGC = HERE.parents[1] / "ugc"
sys.path.insert(0, str(UGC))
from analyze import interpolate, score, summary
from fetch import rows
from plan import plans


def read(path):
    with path.open(encoding="utf8") as f:
        return list(csv.DictReader(f))


def pilot_ids():
    chosen = {}
    for row in sorted(plans(), key=lambda r: hashlib.sha256(r["id"].encode()).digest()):
        if row["split"] == "review" and not row["excluded"]:
            chosen.setdefault((row["id"].split("_")[0], row["height"]), row["id"])
    return set(chosen.values())


def pilot():
    pts = collections.defaultdict(list)
    methods = collections.defaultdict(dict)
    hashes = {}
    for r in read(UGC / "pilot.csv"):
        k = r["id"]
        if hashes.setdefault(k, r["raw_sha256"]) != r["raw_sha256"]:
            raise ValueError("changed input " + k)
        p = dict(B=0, Q=int(r["q"]), Bytes=int(r["bytes"]), SSE=int(r["sse"]), YSSE=int(r["y_sse"]))
        if r["method"] == "baseline":
            pts[k].append(p)
        if p["Q"] == 26:
            p["CPU"] = int(r["encode_cpu_us"])
            group = methods[r["method"]]
            if k in group:
                raise ValueError("duplicate measurement " + k)
            group[k] = p
    ids = pilot_ids()
    if len(ids) != 24 or any(set(group) != ids for group in methods.values()):
        raise ValueError("incomplete pilot")
    base = methods["baseline"]
    for a, b, fields in [
        ("baseline", "simd", ("Bytes", "SSE", "YSSE")),
        ("full-bank", "rebuild", ("SSE", "YSSE")),
    ]:
        for k in ids:
            if any(methods[a][k][f] != methods[b][k][f] for f in fields):
                raise ValueError("unexpected difference " + k)
    print(
        "30-frame pilot | raw reduction % | mean dB change | matched reduction % | wins | CPU ratio"
    )
    for name, group in methods.items():
        matched = wins = 0
        for k, p in group.items():
            # Prefer the exact control if the local rate curve doubles back.
            if base[k]["SSE"] == p["SSE"]:
                estimate = base[k]["Bytes"]
            else:
                match = interpolate(pts[k], p["SSE"])
                if not match:
                    raise ValueError("missing control bracket " + k)
                estimate = match[0]
            matched += estimate
            wins += p["Bytes"] < estimate
        size = sum(p["Bytes"] for p in group.values())
        raw = 1 - size / sum(p["Bytes"] for p in base.values())
        cpu = sum(p["CPU"] for p in group.values()) / sum(p["CPU"] for p in base.values())
        db = statistics.mean(10 * math.log10(base[k]["SSE"] / p["SSE"]) for k, p in group.items())
        print(
            name,
            round(100 * raw, 2),
            round(db, 3),
            round(100 * (1 - size / matched), 2),
            wins,
            round(cpu, 3),
        )

    runtime = read(HERE / "cli.csv")
    if len(runtime) != 2 * len(ids) or {(r["id"], r["method"]) for r in runtime} != {
        (k, m) for k in ids for m in ("baseline", "rebuild")
    }:
        raise ValueError("incomplete CLI check")
    for r in runtime:
        expected = methods[r["method"]][r["id"]]
        if (int(r["bytes"]), int(r["sse"])) != (expected["Bytes"], expected["SSE"]):
            raise ValueError("CLI mismatch " + r["id"])
    print("CLI total encode CPU seconds and mean single-worker decode CPU ms/frame")
    for name in ("baseline", "rebuild"):
        group = [r for r in runtime if r["method"] == name]
        print(
            name,
            sum(int(r["encode_cpu_us"]) for r in group) / 1e6,
            statistics.mean(float(r["decode_1_cpu_us"]) for r in group) / 1000,
        )


def review(folder):
    old = json.loads((UGC / "points.json").read_text())
    new = json.loads((folder / "points.json").read_text())
    samples = []
    for r, w in zip(rows(), plans(), strict=True):
        if w["split"] != "review" or w["excluded"]:
            continue
        k = r["id"]
        if old[k]["SHA256"] != new[k]["SHA256"]:
            raise ValueError("changed pixels " + k)
        samples.append(score(r, w, new[k]))
    if {s["id"] for s in samples} != set(new) or set(old) != set(new):
        raise ValueError("different review IDs")
    for name, records in [("scores", samples), ("summary", summary(samples))]:
        if read(folder / (name + ".csv")) != [{k: str(v) for k, v in r.items()} for r in records]:
            raise ValueError("stale report " + name)
    print(
        "Full windows | clips | smaller | equal or higher PSNR | both | raw reduction % | mean dB change"
    )
    for label, keys in [
        ("all", set(new)),
        ("outside pilot", set(new) - pilot_ids()),
        ("gaming", {k for k in new if k.startswith("Gaming_")}),
        ("animation", {k for k in new if k.startswith("Animation_")}),
    ]:
        pairs = [(old[k]["Pata"], new[k]["Pata"]) for k in sorted(keys)]
        better = [(b["Bytes"] < a["Bytes"], b["SSE"] <= a["SSE"]) for a, b in pairs]
        delta = statistics.mean(10 * math.log10(a["SSE"] / b["SSE"]) for a, b in pairs)
        size = 1 - sum(b["Bytes"] for a, b in pairs) / sum(a["Bytes"] for a, b in pairs)
        print(
            label,
            len(keys),
            sum(s for s, q in better),
            sum(q for s, q in better),
            sum(s and q for s, q in better),
            round(100 * size, 2),
            round(delta, 3),
        )


if __name__ == "__main__":
    pilot()
    review(HERE)
    review(HERE / "reference")
