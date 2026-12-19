"""Offline invariants for the frozen inputs, quality matching and exclusions."""

import csv
import json
import math
import unittest

from diagnostics import historical

from analyze import interpolate, pooled, psnr, score, summary
from control import selected
from fetch import ROOT, rows
from plan import plans


def records(path):
    with (ROOT / path).open(encoding="utf8") as f:
        return list(csv.DictReader(f))


class Audit(unittest.TestCase):
    def test_sources(self):
        data = rows()
        self.assertEqual(len(data), 239)
        for key in ["id", "md5", "sha256", "url"]:
            self.assertEqual(len({r[key] for r in data}), len(data))
        splits = {s: {r["creator"] for r in data if r["split"] == s} for s in ["holdout", "review"]}
        self.assertTrue(splits["review"].isdisjoint(splits["holdout"]))
        self.assertEqual(len(splits["review"] | splits["holdout"]), 221)
        self.assertEqual(sum(r["split"] == "holdout" for r in data), 55)
        self.assertEqual(len({r["category"] for r in data}), 12)
        audit = records("audit.csv")
        self.assertEqual(len({r["thumb_sha256"] for r in audit}), 239)
        self.assertEqual(sum(int(r["frames"]) for r in audit), 142593)
        for r, a, h, p, w in zip(
            data, audit, records("raw-headers.csv"), plans(), records("windows.csv"), strict=True
        ):
            self.assertEqual(r["id"], a["id"])
            self.assertEqual(r["id"], h["id"])
            self.assertEqual((a["width"], a["height"]), (h["width"], h["height"]))
            self.assertIn(r["id"], r["credit"])
            self.assertTrue(
                r["url"].startswith(
                    "https://storage.googleapis.com/ugc-dataset/original_videos_h264/"
                    + r["id"]
                    + "_"
                )
            )
            self.assertEqual({k: str(v) for k, v in p.items()}, w)
            self.assertGreaterEqual(p["first"], 0)
            self.assertLessEqual(p["first"] + p["frames"], int(a["frames"]))

    def test_history(self):
        old = records("historical.csv")
        self.assertEqual(len(old), 32)
        self.assertEqual(sum(int(r["research_bytes"]) for r in old), 29289756)
        self.assertEqual(sum(int(r["mpeg1_bytes"]) for r in old), 40087713)
        self.assertAlmostEqual(pooled(historical(old, records("historical-mpeg.csv"))), 27.46841458)

    def test_matching(self):
        def point(b, q, sse, size):
            return dict(B=b, Q=q, SSE=sse, Bytes=size)

        left, right = point(0, 7, 100, 400), point(0, 8, 400, 100)
        self.assertAlmostEqual(interpolate([left, right], 200)[0], 200)
        self.assertEqual(interpolate([left, right], 100)[0], 400)
        self.assertIsNone(interpolate([left, right], 500))
        self.assertIsNone(interpolate([left, point(2, 8, 400, 100)], 200))
        self.assertIsNone(interpolate([left, point(0, 9, 400, 100)], 200))
        self.assertEqual(interpolate([left, right, point(2, 8, 200, 150)], 200)[0], 150)
        self.assertAlmostEqual(psnr(10, 10), 20 * math.log10(255))
        self.assertEqual(
            pooled(
                [
                    dict(pata_bytes=50, mpeg1_est_bytes=100),
                    dict(pata_bytes=950, mpeg1_est_bytes=900),
                ]
            ),
            0,
        )

    def test_results(self):
        points = json.loads((ROOT / "points.json").read_text())
        raw = json.loads((ROOT / "control.json").read_text())
        ids = {w["id"] for w in plans() if w["split"] == "review" and not w["excluded"]}
        self.assertEqual(set(points), ids)
        self.assertEqual(len(ids), 183)
        self.assertEqual(set(raw), {w["id"] for w, r in selected()})
        self.assertEqual(len(raw), 36)
        for data, filename in [(points, "scores.csv"), (raw, "control.csv")]:
            self.assertEqual(len({p["SHA256"] for p in data.values()}), len(data))
            results = [
                score(r, w, data[r["id"]])
                for r, w in zip(rows(), plans(), strict=True)
                if r["id"] in data
            ]
            self.assertEqual(
                [{k: str(v) for k, v in r.items()} for r in results], records(filename)
            )
            if data is points:
                self.assertEqual(
                    [{k: str(v) for k, v in r.items()} for r in summary(results)],
                    records("summary.csv"),
                )


if __name__ == "__main__":
    unittest.main()
