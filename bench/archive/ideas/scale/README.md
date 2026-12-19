# Finding motion at two scales

Historical measurements. See the [current encoder review](../../../hd/review/README.md).

**Keeping both searches saved another 1.10 percentage points over MPEG-1 at matched YUV PSNR.** The 18.59% control was the control. The [follow-up study](refine/README.md) reached **20.60%**. The new trial reduced actual Pata files by 5.14 MB (1.28%) across the HD review and used about 12% more encoding CPU. It uses the same 80-decision decoder, bitstream and fixed group boundaries. Decode speed was not measured.

| Search on difficult tiles | Savings vs MPEG-1 | Median | Pata MB | Mean PSNR | Luma SSIM | Encode CPU change |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| HD control | 18.59% | 29.09% | 401.65 | 39.1341 dB | 0.94844 | — |
| Two-pixel grid | 19.32% | 30.31% | 397.42 | 39.1267 dB | 0.94831 | +6.5% |
| **Both searches** | **19.69%** | **30.09%** | **396.51** | **39.1370 dB** | **0.94850** | **+11.9%** |

The 20% target applies to the total. At the new trial’s measured quality the gap is **0.31 percentage points**, equivalent to 1.52 MB or 0.38% of the remaining Pata bytes. The two-pixel grid has a slightly better median. Keeping both matches did more for large files and improved all 46 videos in the highest motion quarter.

| Selection | Videos | HD control | Both searches | Gain (points) | Improved |
| --- | ---: | ---: | ---: | ---: | ---: |
| All | 183 | 18.59% | 19.69% | +1.10 | 175 |
| Pilot | 48 | 19.59% | 20.84% | +1.25 | 45 |
| Outside pilot | 135 | 18.32% | 19.38% | +1.06 | 130 |
| 720p | 99 | 16.89% | 18.16% | +1.27 | 95 |
| 1080p | 84 | 19.54% | 20.55% | +1.00 | 80 |
| Highest motion quarter | 46 | 13.16% | 14.45% | +1.29 | 46 |
| Gaming | 33 | 15.12% | 16.16% | +1.04 | 33 |
| Sports | 11 | 12.61% | 13.33% | +0.72 | 11 |

Improved counts higher matched savings versus the control. Five videos tied and three regressed. Removing any one video leaves a gain between 1.07 and 1.14 points. Files shrank on 170 clips, including 119 with equal or better YUV PSNR. The largest matched regressions were CoverSong_720P-014c (−2.90 points) and HowTo_1080P-03fd (−1.86 points). The trial beat MPEG-1 on 176 clips and reached 20% on 139.

## Quality checks

Mean YUV PSNR rose 0.0029 dB. The worst whole-clip change was −0.0217 dB on Animation_1080P-3dbf. No frame lost 1 dB. One video lost at least 0.5 dB over a 15-frame interval, compared with 14 when adding [adaptive restarts](../quality/README.md) to the earlier #1 + #4 experiment.

We re-encoded the two previous restart outliers and the new worst interval, checked packet sizes and decoded both versions with the unchanged four-worker HD player. FFmpeg libvmaf measured the following changes. These selected checks cannot establish average perceptual quality.

- On [LyricVideo_1080P-63d4](spotchecks/LyricVideo_1080P-63d4.csv), frames 17–31 fell from 71.88 to 71.32 dB. Both had very low absolute error. Mean VMAF over those frames fell from 97.017 to 96.984, and float SSIM changed from 0.999969 to 0.999963.
- On [Gaming_1080P-66d2](spotchecks/Gaming_1080P-66d2.csv), Pata saved 61,972 bytes. VMAF changed by −0.011 over the clip and +0.002 on frames 30–44, where moving the restart had previously cost 1.44.
- On [LyricVideo_720P-47a9](spotchecks/LyricVideo_720P-47a9.csv), Pata saved 27,046 bytes. VMAF changed by +0.008 over the clip and −0.003 on frames 30–44.

## How to find a second motion candidate

The earlier HD search compares every fourth row of a 16×16 luma tile on an eight-pixel grid and refines the winner down to half a pixel. The ordinary local search remains eligible in every experiment. Only costly tiles enter wide search.

- **Denser wide search** halves the grid spacing to four pixels, keeping the full-resolution image. It gained 0.49 points on the first 24 videos with roughly 18% more encoding CPU. We stopped this trial there.
- **Four-pixel grid** replaces the wide search with sixteen 4×4 luma averages per tile. Go SIMD compares neighboring offsets in parallel. The search extends to ±60 pixels on forward anchors and ±36 pixels on intermediate frames. For intermediate frames, search the past and future independently, convert both matches to the existing motion units and test the past, future and blend at full resolution. Refine down to half a pixel.
- **Two-pixel grid** uses overlapping 4×4 averages for twice as many positions on each axis. The same sixteen samples represent a tile. Both reduced-image trials also change the search radius and the refinement steps, so their gains measure the whole search change.
- **Both searches** keeps the original wide search. If the winning cost still exceeds Pata’s existing threshold, try the four-pixel grid too. The encoder compares the extra prediction using its usual estimate of residual and motion bits plus reconstruction error. Only the winning vector and mode are sent. At padded 1920×1088, the three additional luma buffers use about 0.75 MiB per encoder, compared with 3 MiB for the two-pixel grid.

The pilot contains two clips per category and height. We used the [existing split](../inputs.py) to test 24 first, then the other 24. The two-pixel search gained 1.24 points on the first 24 and 0.36 on the second. A fresh control on the second 24 exactly reproduced file sizes and every frame’s errors and luma SSIM. Control CPU elsewhere comes from the earlier study. CPU differences are approximate because runs had different concurrent loads.

## Method and reproduction

These are the [same 183 HD review excerpts](../quality/README.md) and 16,214 frames. The 55 reserved videos remain untouched. Each comparison uses q26, fixed groups of up to 30 frames, the same final partial groups, and the same decoder. All raw excerpts are verified by SHA-256. Savings use one minus total Pata bytes divided by total estimated MPEG-1 bytes. For each excerpt, interpolate log bytes between adjacent MPEG-1 quantizers at the measured YUV PSNR and use the smaller of the estimates with zero and two B-frames. A change in percentage points uses each encoder’s own matched reference. A direct size change uses actual Pata bytes.

The [measurements](points.json) contain per-frame errors, block luma SSIM in millionths, byte counts and encoder CPU times. The [summary](summary.csv) includes category and motion splits. [Changes](changes.csv) includes each video’s worst frame and worst 15-frame interval. The interval is measured using pooled squared errors. The quality thresholds identify regressions to inspect and do not imply perceptual equivalence.
