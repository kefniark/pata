"""Run with python3 -m unittest discover -s bench/overview."""
from itertools import chain
import unittest

import codec_map
import report


class FrameTimes(unittest.TestCase):
    def test_pooled_tail(self):
        rows = report.load()
        summary = list(report.summary(rows))
        self.assertEqual(len(summary), 36)
        for entry in summary:
            selected = [r for r in rows if r['codec'] == entry['codec']
                        and r['workers'] == entry['workers']
                        and entry['height'] in ('all', r['height'])]
            times = sorted(chain.from_iterable(r['frame_ns'] for r in selected))
            self.assertEqual(len(times), 4320 if entry['height'] == 'all' else 2160)
            self.assertEqual(entry['dataset'], 'codec_comparison')
            self.assertEqual(entry['source_frames'], entry['clips'] * 30)
            self.assertEqual(entry['replays'], 6)
            self.assertEqual(entry['samples'], entry['source_frames'] * entry['replays'])
            self.assertEqual(entry['samples'], len(times))
            self.assertEqual(entry['over_10ms'], sum(t > 10_000_000 for t in times))
            # Leave exactly floor(1% of samples) above the selected rank.
            self.assertEqual(entry['p99_ms'], round(times[-1-len(times)//100]/1e6, 5))

    def test_hd_quality_target(self):
        rows = report.load()
        hd = {r['id']: r['size'] for r in rows if r['codec'] == 'pata'}
        self.assertEqual(len(hd), 24)
        for r in rows:
            self.assertEqual(r['pata'], hd[r['id']])
        refs = {r['codec']: r['matched'] for r in report.summary(rows)
                if r['height'] == 'all' and r['workers'] == 1 and r['matched']}
        self.assertEqual(refs, dict(mpeg1=24, mpeg2=24, h264=24, vp9=24, pfv=21))

    def test_codec_map(self):
        data = codec_map.points()
        self.assertEqual({k: (round(rate, 2), n) for k, (rate, n) in data.items()}, {
            "Pata": (5.83, 89), "MPEG-1": (6.67, 695), "H.264": (4.31, 3051),
            "VP9": (4.07, 2011), "H.265": (4.15, 2731),
        })
        self.assertEqual(codec_map.chart(data), codec_map.OUTPUT.read_text(encoding="utf8"))

    def test_only_interpolate_adjacent_settings(self):
        a = {"q": 28, "bytes": 400, "psnr_db": 42}
        b = {"q": 29, "bytes": 100, "psnr_db": 40}
        self.assertEqual(report.interpolate_sizes([a, b], 41), [200])
        self.assertEqual(report.interpolate_sizes([a, b], 39), [])
        self.assertEqual(report.interpolate_sizes([a, dict(b, q=30)], 41), [])

    def test_buffered_coverage(self):
        import contextlib
        import io
        with contextlib.redirect_stdout(io.StringIO()):
            game = list(report.playback())
        self.assertEqual([r['workers'] for r in game], [1, 2, 4])
        for r in game:
            self.assertEqual(r['starts'], 24 * 4)
            self.assertEqual(r['intervals'], (1301 - 24) * 4)
            self.assertLessEqual(r['gap99_ms'], r['gap999_ms'])
            self.assertLessEqual(r['gap999_ms'], r['worst_ms'])


if __name__ == "__main__":
    unittest.main()
