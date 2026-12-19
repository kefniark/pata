"""Recompute the motion search comparison from per-frame measurements."""

import argparse
import json
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent.parent / "quality"))
from report import score, groups, compare, distribution, summarize
from inputs import subset
from study import analyze, bank, db, original, verify

HERE = Path(__file__).resolve().parent
ISOLATED = ("latesatd", "splitreach")
SCREEN = set(subset(1))
REPEAT = set(subset(0))


def variants(k):
    if k in SCREEN:
        return ("fine", "pyramid", "dense", "dual")
    if k in REPEAT:
        return ("fine", "pyramid", "control", "dual")
    return ("fine", "dual")


previous = json.loads((HERE.parent / "quality/points.json").read_text())
accepted = "fixed_directions"


def check(k, r, ref=None):
    if ref is None:
        verify(k, previous[k])
        base = previous[k]["variants"][accepted]
        names = variants(k)
    else:
        base = check(k, ref)["variants"]["dual"]
        names = (*ISOLATED, "finalists") if k in SCREEN else ("finalists",)
    if set(r["variants"]) != set(names) or r["sha256"] != db[k]["SHA256"]:
        raise ValueError("variant or input drift " + k)
    for name, x in r["variants"].items():
        frames = x["Quality"]
        if len(frames) != db[k]["Frames"] or any(
            not 0 <= y <= s or s == 0 or abs(sim) > 1000000 for s, y, sim in frames
        ):
            raise ValueError(("invalid frame", k, name))
        if any(
            sum(f[i] for f in frames) != x[key] for i, key in enumerate(("SSE", "YSSE"))
        ):
            raise ValueError(("invalid totals", k, name))
        if name == "control" and any(
            x[f] != base[f] for f in ("Bytes", "Quality", "SSE", "YSSE")
        ):
            raise ValueError("control drift " + k)
    # Only the original two-scale study has fresh control times on the repeat set.
    return dict(
        sha256=r["sha256"],
        lengths=original(db[k]["Frames"]),
        variants={"control": base, **r["variants"]},
        extra={"hd": previous[k]["extra"]["hd"] + r["mpeg"]},
    )


def export_html(html, scores, totals, selections):
    by_trial = {}
    for k, row in scores.items():
        for name, x in row.items():
            by_trial.setdefault("hd" if name == "control" else name, {})[k] = x
    summary = [
        dict(r, variant="hd" if r["variant"] == "control" else r["variant"])
        for r in sorted(totals, key=lambda x: -x["gain_pp"])
    ]
    template = (HERE.parent / "report.html.in").read_text()
    payload = json.dumps(
        dict(summary=summary, scores=by_trial, groups=selections),
        separators=(",", ":"),
    ).replace("<", r"\u003c")
    html.parent.mkdir(parents=True, exist_ok=True)
    html.write_text(template.replace("__DATA__", payload))


def report(data, out, html=None, reference=None):
    if set(data) != set(db):
        raise ValueError("incomplete review")
    records = {k: check(k, r, reference[k] if reference else None) for k, r in data.items()}
    names = (*ISOLATED, "finalists") if reference else ("dense", "pyramid", "fine", "dual")
    scores = {k: {v: score(k, r, v) for v in r["variants"]} for k, r in records.items()}
    changes = {
        k: {
            v: compare(k, r, v, scores[k], ("control", v))
            for v in scores[k]
            if v != "control"
        }
        for k, r in records.items()
    }
    totals = []
    counts = []
    selections = {"screen": sorted(SCREEN), "repeat": sorted(REPEAT)}
    selections.update((g, keys) for g, keys in groups(records) if g != "changed")
    for g, ks in selections.items():
        base = [scores[k]["control"] for k in ks]
        for v in ("control", *names):
            if not all(v in scores[k] for k in ks):
                continue
            rows = [scores[k][v] for k in ks]
            summary = summarize(g, rows)
            leave = [
                analyze.pooled(rows[:i] + rows[i + 1 :])
                - analyze.pooled(base[:i] + base[i + 1 :])
                for i in range(len(ks))
            ]
            summary.update(
                improved=sum(x["saving_pct"] > y["saving_pct"] for x, y in zip(rows, base)),
                delta_db=round(summary["mean_psnr"] - summarize(g, base)["mean_psnr"], 6),
                leave_min_pp=round(min(leave), 6),
                leave_max_pp=round(max(leave), 6),
                gain_pp=round(analyze.pooled(rows) - analyze.pooled(base), 6),
                bytes_change_pct=round(
                    100
                    * (
                        sum(r["pata_bytes"] for r in rows)
                        / sum(r["pata_bytes"] for r in base)
                        - 1
                    ),
                    5,
                ),
                cpu_change_pct=round(
                    100
                    * (
                        sum(r["encode_us"] for r in rows)
                        / sum(r["encode_us"] for r in base)
                        - 1
                    ),
                    4,
                ),
            )
            totals.append(summary)
            if v != "control":
                counts.append(distribution(g, [changes[k][v] for k in ks]))
    if html:
        export_html(html, scores, totals, selections)
    out.mkdir(exist_ok=True, parents=True)
    analyze.write(out / "summary.csv", totals)
    analyze.write(out / "distribution.csv", counts)
    analyze.write(
        out / "scores.csv", [x for rows in scores.values() for x in rows.values()]
    )
    analyze.write(
        out / "changes.csv",
        sorted(
            [
                {k: v for k, v in x.items() if k not in ("changed", "adaptive_lengths")}
                for rows in changes.values()
                for x in rows.values()
            ],
            key=lambda x: (x["comparison"], x["delta_db"]),
        ),
    )


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("output", type=Path)
    ap.add_argument("--html", type=Path)
    ap.add_argument("--refine", action="store_true", help="compare with two-scale motion search")
    args = ap.parse_args()
    reference = json.loads((HERE / "points.json").read_text()) if args.refine else None
    study = HERE / "refine" if args.refine else HERE
    data = json.loads((study / "points.json").read_text())
    report(data, args.output, args.html, reference)


if __name__ == "__main__":
    main()
