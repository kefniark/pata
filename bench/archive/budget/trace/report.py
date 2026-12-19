"""Recompute the byte attribution of the fixed HD packets without re-encoding."""

import argparse
import csv
import json
import math
from pathlib import Path

HERE = Path(__file__).resolve().parent
BENCH = HERE.parents[1]
ROLES = ("key", "anchor", "mid", "leaf")
SYNTAX = (
    "tile_flags",
    "mode_flags",
    "vectors",
    "block_flags",
    "dc",
    "low",
    "middle",
    "high",
)
CODERS = ("JointBits", "SignBits", "BinaryBits", "RawBits")


def check(key, t, hd):
    """Require the same packet sizes and schedule as the balanced HD control."""
    n = hd["Frames"]
    groups = (n + 29) // 30
    width = hd["Width"] // 16
    height = (hd["Height"] + 15) // 16
    counts = [groups, 0, 0, 0]
    for start in range(0, n, 30):
        left = min(n - start, 30) - 1
        for i in range(0, left, 4):
            span = min(left - i, 4)
            counts[1] += 1
            counts[2] += int(span > 1)
            counts[3] += max(0, span - 2)
    expected = dict(
        Groups=groups,
        Bytes=hd["hd"]["Bytes"],
        HeaderBytes=86 * groups,
        BandBytes=12 * groups * min(4, height),
        Frames=counts,
        Tiles=width * height * (n - groups),
    )
    for field, value in expected.items():
        if t[field] != value:
            raise ValueError(f"{key} {field} mismatch")
    if t["Skipped"] + max(t["Active"], t["Moving"]) > t["Tiles"]:
        raise ValueError(f"{key} inter tile counts")
    rows = t["SyntaxBits"]
    if len(rows) != len(ROLES) or any(len(r) != len(SYNTAX) for r in rows):
        raise ValueError(f"{key} syntax shape")
    for total in [sum(sum(r) for r in rows), sum(t[name] for name in CODERS)]:
        if not math.isclose(total, t["ModelBits"], abs_tol=0.01):
            raise ValueError(f"{key} modeled bit totals")
    if t["JointEntropy"] > t["JointBits"] + 0.01:
        raise ValueError(f"{key} joint entropy")


def summarize(name, traces):
    def total(key):
        return sum(t[key] for t in traces)

    size = total("Bytes")

    def share(bits):
        return round(100 * bits / (8 * size), 5)

    metadata = total("HeaderBytes") + total("BandBytes")
    model = total("ModelBits")
    row = dict(
        group=name,
        clips=len(traces),
        frames=sum(sum(t["Frames"]) for t in traces),
        bytes=size,
        header_bytes=total("HeaderBytes"),
        band_bytes=total("BandBytes"),
        refill_bytes=size - metadata,
        model_bits=round(model, 3),
        residual_bits=round(8 * (size - metadata) - model, 3),
        metadata_pct=share(8 * metadata),
    )
    for i, role in enumerate(ROLES):
        row[role + "_frames"] = sum(t["Frames"][i] for t in traces)
        row[role + "_pct"] = share(sum(sum(t["SyntaxBits"][i]) for t in traces))
    syntax = [
        sum(r[j] for t in traces for r in t["SyntaxBits"]) for j in range(len(SYNTAX))
    ]
    for field, bits in zip(SYNTAX, syntax):
        row[field + "_pct"] = share(bits)
    row["coeff_pct"] = share(sum(syntax[4:]))
    row["chroma_coeff_pct"] = share(total("ChromaCoeffBits"))
    for field, key in zip(("joint", "sign", "binary", "raw"), CODERS):
        row[field + "_pct"] = share(total(key))
    for key in ("Joint", "Binary"):
        row[key.lower() + "_entropy_pct"] = share(total(key + "Entropy"))
        row[key.lower() + "_gap_pct"] = share(
            total(key + "Bits") - total(key + "Entropy")
        )
    row["inter_tiles"] = total("Tiles")
    for key in ("Skipped", "Moving", "Active"):
        row[key.lower() + "_tiles_pct"] = round(100 * total(key) / total("Tiles"), 5)
    return row


def mix(name, traces, i, role):
    frames = sum(t["Frames"][i] for t in traces)
    parts = [sum(t["SyntaxBits"][i][j] for t in traces) for j in range(len(SYNTAX))]
    total = sum(parts)
    row = dict(
        group=name,
        role=role,
        frames=frames,
        modeled_bytes_per_frame=round(total / 8 / frames, 2),
    )
    for field, bits in zip(SYNTAX, parts):
        row[field + "_pct"] = round(100 * bits / total, 5)
    row["coeff_pct"] = round(100 * sum(parts[4:]) / total, 5)
    return row


def write(path, rows):
    with path.open("w", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=rows[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--output", type=Path, required=True)
    cli.add_argument("--points", type=Path, default=HERE.parent / "points.json")
    args = cli.parse_args()
    hd = json.loads((BENCH / "hd/points.json").read_text())
    traces = {k: v["trace"] for k, v in json.loads(args.points.read_text()).items()}
    if len(hd) != 48 or traces.keys() != hd.keys():
        raise ValueError("expected the original 48 HD windows")
    for k in hd:
        check(k, traces[k], hd[k])
    with (BENCH.parent / "ugc/audit.csv").open() as f:
        motion = {r["id"]: float(r["motion"]) for r in csv.DictReader(f)}
    with (BENCH.parent / "ugc/manifest.csv").open() as f:
        categories = {r["id"]: r["category"] for r in csv.DictReader(f)}
    by_motion = sorted(hd, key=motion.__getitem__)
    groups = {"all": list(hd)}
    for h in (720, 1080):
        groups[str(h)] = [k for k in hd if hd[k]["Height"] == h]
    for i in range(4):
        groups[f"motion_q{i + 1}"] = by_motion[12 * i : 12 * (i + 1)]
    for category in sorted({categories[k] for k in hd}):
        groups[category] = [k for k in hd if categories[k] == category]
    args.output.mkdir(parents=True, exist_ok=True)
    write(
        args.output / "attributions.csv",
        [summarize(name, [traces[k] for k in keys]) for name, keys in groups.items()],
    )
    write(
        args.output / "frame-mix.csv",
        [
            mix(name, [traces[k] for k in keys], i, role)
            for name, keys in groups.items()
            for i, role in enumerate(ROLES)
        ],
    )
    write(
        args.output / "clip-attributions.csv",
        [summarize(k, [traces[k]]) for k in sorted(hd)],
    )


if __name__ == "__main__":
    main()
