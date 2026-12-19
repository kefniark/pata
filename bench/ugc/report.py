"""Build an offline single-file report with no external assets."""

import csv
import json
import pathlib
import sys

from diagnostics import historical

from fetch import ROOT


def read(path):
    with (ROOT / path).open(encoding="utf8") as f:
        return list(csv.DictReader(f))


def pack():
    audit = {r["id"]: r for r in read("audit.csv")}
    headers = {r["id"]: r for r in read("raw-headers.csv")}
    data = []
    paired_ids = set(json.loads((ROOT.parent / "archive/hd/points.json").read_text()))
    for kind, file in [
        ("review", "scores.csv"),
        ("rebuild", "../archive/rebuild/scores.csv"),
        ("reference", "../archive/rebuild/reference/scores.csv"),
        ("hd", "../archive/hd/full/scores.csv"),
        ("anchor", "../archive/anchor/full/scores.csv"),
        ("partition", "../archive/partition/scores.csv"),
        ("raw", "control.csv"),
    ]:
        for r in read(file):
            k = r["id"]
            source = kind
            if kind == "anchor":
                source = {"hd": "two", "both": "combined"}[r["variant"]]
            elif kind == "partition" and k not in paired_ids:
                source = "extra"
            data.append(
                [
                    source,
                    k,
                    r["category"],
                    int(r["height"]),
                    int(r["pata_bytes"]),
                    float(r["mpeg1_est_bytes"] or 0),
                    int(r["nearest_bytes"]),
                    int(r["frames"]),
                    float(r["pata_psnr"]),
                    float(r["nearest_psnr"]),
                    float(audit[k]["motion"]),
                    headers[k]["fps"],
                ]
            )
    old = read("historical.csv")
    for r, matched in zip(old, historical(old, read("historical-mpeg.csv")), strict=True):
        data.append(
            [
                "archive",
                r["id"],
                r["category"],
                int(r["id"].split("-")[-1]),
                int(r["research_bytes"]),
                matched["mpeg1_est_bytes"],
                int(r["mpeg1_bytes"]),
                48,
                float(r["research_db"]),
                float(r["mpeg1_db"]),
                None,
                None,
            ]
        )
    return data


if __name__ == "__main__":
    template = (ROOT / "report.html.in").read_text(encoding="utf8")
    payload = json.dumps(pack(), separators=(",", ":")).replace("<", "\\u003c")
    out = pathlib.Path(sys.argv[1])
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(template.replace("__REVIEW_ROWS__", payload), encoding="utf8")
