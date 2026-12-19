# Combining experiments 1, 2 and 4

Historical measurements. See the [current encoder review](../../../hd/review/README.md).

**Pata saved 19.83% against MPEG-1 at matched YUV PSNR**, up 2.10 percentage points on the same 48 HD videos. Wider search on intermediate frames, adaptive restarts and motion-vector pricing worked together. The combined gain was within 0.0051 points of the sum of the [three independent gains](../README.md). The accepted encoder, decoder, format and settings remain unchanged.

| Encoder | Savings vs MPEG-1 | Gain (points) | Improved / 48 | Pata bytes vs control | Mean Δ PSNR | Encoder CPU |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| HD control | 17.73% | — | — | — | — | — |
| 1 Wider search | 18.92% | +1.194 | 40 | −1.29% | +0.006 dB | +13.4% |
| 2 Adaptive restarts | 18.41% | +0.680 | 29 | −1.52% | +0.008 dB | −0.8% |
| 4 Motion code costs | 17.95% | +0.219 | 40 | −0.49% | −0.016 dB | +1.6% |
| **1 + 2 + 4** | **19.83%** | **+2.099** | **41** | **−3.29%** | **−0.002 dB** | **+10.4%** |

The combination improved over wider search alone on 38 clips, gaining another 0.905 points overall. At q26, 45 files shrank relative to the HD control, two grew and one stayed the same. Total size fell from 86,677,274 to 83,821,390 bytes. Mean PSNR moved from 39.617 to 39.614 dB. Four clips lost more than 0.1 dB.

The [subsequent review](../quality/README.md) measured #1 + #4 with and without adaptive restarts on all 183 videos.

## Where it helped

| Selection | Videos | HD control | 1 + 2 + 4 | Gain (points) | Improved |
| --- | ---: | ---: | ---: | ---: | ---: |
| 720p | 24 | 19.61% | 22.05% | +2.44 | 22 |
| 1080p | 24 | 16.51% | 18.38% | +1.87 | 19 |
| Highest motion | 12 | 12.36% | 14.65% | +2.29 | 10 |
| Gaming and sports | 8 | 8.87% | 10.80% | +1.93 | 6 |
| First of each pair | 24 | 13.03% | 14.91% | +1.89 | 20 |
| Second of each pair | 24 | 24.28% | 26.70% | +2.42 | 21 |

45 clips beat MPEG-1 and 37 reached 20%. Median savings were 32.28%. Removing any one clip left an aggregate gain of 1.95 to 2.26 points. Larger videos weigh more in the aggregate. The two halves have both been used for development. The [183-video review](../../anchor/full/README.md) still stands at 17.18% for the accepted HD build. This pilot leaves 135 other review videos and the separate 55 reserved videos untested with this combination.

## Why the restart policy matters

For the main comparison both codecs start new groups on the same frames. Adaptive restarts moved boundaries on 43 videos, keeping the group count and 30-frame maximum. With [MPEG-1 held to its original boundaries](fixed_mpeg.csv) and the exact same combined Pata files, savings rise to **20.57%**. The estimated MPEG-1 total changes from 104.55 MB to 105.53 MB. We retain the shared-boundary comparison for continuity with the earlier ranking.

On Gaming_1080P-66d2, a [separate diagnostic run](gaming-fixed.json) kept both motion changes and restored the original Pata groups. All three runs use the same 77 input frames.

| Encoder | Group lengths | Bytes | YUV PSNR | Savings vs MPEG-1 |
| --- | --- | ---: | ---: | ---: |
| HD control | 30 / 30 / 17 | 5,885,238 | 35.0946 dB | −23.00% |
| 1 + 4 | 30 / 30 / 17 | 5,841,100 | 35.0938 dB | −22.09% |
| 1 + 2 + 4 | 17 / 30 / 30 | 5,777,674 | 34.6840 dB | −26.01% |

Moving the restarts saved another 63,426 bytes but cost 0.410 dB relative to 1 + 4. The quality loss comes from the restart decision on this clip. A useful next comparison would test 1 + 4 across all 48 and measure the incremental value of scheduling before adopting it. A decision to change restarts should use an encoder-side quality and size estimate that can retain the original schedule.

## Measurement and reproduction

We encoded and decoded 4,385 frames per build. All 48 raw hashes, dimensions and frame counts matched. The fresh control reproduced the [archived pilot](../../anchor/points.json) byte count and both squared errors on every clip. The [matched comparison](../../../ugc/protocol.md) uses the smaller of two interpolated MPEG-1 estimates at each output's own YUV PSNR, with zero or two B-frames. We added seven quantizer measurements to bracket all targets. Aggregate savings use the ratio of summed bytes. PSNR differences average across clips. See the [summary](summary.csv), [per-clip scores](scores.csv) and [raw measurements](points.json).

The control and combination ran in shuffled blocks with up to 16 concurrent single-threaded jobs on a Ryzen 7 5700U. Encoder CPU includes offline scheduling. The earlier individual trials use their own control. Contention limits timing comparisons across runs. The unchanged 80-decision player used 32.94 and 31.50 CPU seconds respectively in a single timed decode per group. Treat that 4.4% decrease as indicative only.

Regenerate the tables and interactive report from the archived data in the repository root.

```sh
work=$(mktemp -d)
python3 bench/archive/ideas/results.py "$work/offline" --combined --html bench/runs/ideas-combined.html
for name in summary scores fixed_mpeg
do
    diff "bench/ideas/combined/$name.csv" "$work/offline/$name.csv"
done
```
