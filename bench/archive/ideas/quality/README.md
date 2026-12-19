# Quality across the HD review

Historical measurements. See the [current encoder review](../../../hd/review/README.md).

**#1 + #3 + #4 was measured as the 18.59% HD encoder.** Keeping a separate motion candidate for each prediction direction (#3) gave up 0.24 percentage points of aggregate savings compared with moving restarts (#2). It did slightly better on gaming and avoided the large quality swings. Its cost was about 5% more encoding CPU than #1 + #4. The decoder, bitstream and fixed 30-frame grouping are unchanged.

Wider intermediate motion search and motion-vector pricing improved matched savings on 170 of 183 videos, including 126 of the 135 outside the pilot. Moving restarts added 0.56 percentage points overall and just 0.16 points on gaming. It introduced sustained quality drops in several categories. The 17.18% control is preserved for reproduction. The module default is unchanged.

## Same 183 videos and 16,214 frames

| Configuration | Savings vs MPEG-1 | Median | Actual MB | Mean PSNR | Luma SSIM | Encode CPU vs HD |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| HD control | 17.18% | 28.18% | 408.07 | 39.1366 dB | 0.94842 | — |
| #1 + #4 | 18.27% | 28.62% | 402.54 | 39.1262 dB | 0.94834 | +11.8% |
| **#1 + #3 + #4** | **18.59%** | **29.09%** | **401.65** | **39.1341 dB** | **0.94844** | **+17.5%** |
| #1 + #4 with #2 adaptive restarts | 18.83% | 29.94% | 396.82 | 39.1350 dB | 0.94856 | +12.1% |

| Selection | Videos | HD | #1 + #4 | Add #3 | Add #2 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Original pilot | 48 | 17.73% | 19.19% | 19.59% | 19.83% |
| Additional review | 135 | 17.03% | 18.02% | 18.32% | 18.56% |
| 720p | 99 | 15.27% | 16.52% | 16.89% | 16.99% |
| 1080p | 84 | 18.25% | 19.25% | 19.54% | 19.86% |
| Highest motion quarter | 46 | 11.25% | 12.72% | 13.16% | 13.20% |
| Gaming | 33 | 13.82% | 14.86% | 15.12% | 15.02% |
| Sports | 11 | 11.01% | 12.30% | 12.61% | 12.65% |

Every percentage compares total Pata bytes to total estimated MPEG-1 bytes at each output’s measured YUV PSNR. The main comparison uses identical restart frames for both codecs. When only Pata moves restarts, the [fixed MPEG-1 sensitivity check](fixed_mpeg.csv) gives 19.56%. Neither comparison reaches the 20% aggregate target. At q26, #1 + #4 reduced actual Pata bytes by 1.36%. Adding #2 saved another 1.42%. Adding #3 instead saved another 0.22%.

## How often quality changed

Each row compares the same frames across two encodes. Counts are videos out of 183. The thresholds highlight cases to inspect and do not establish perceptual visibility.

| Change | Mean Δ PSNR | Worst clip | Lost ≥0.1 dB | Gained ≥0.1 dB | Any 15 frames lost ≥0.5 dB | Any frame lost ≥1 dB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| #1 + #4 vs HD | −0.0104 | −0.105 | 1 | 0 | 0 | 0 |
| Add #3 to #1 + #4 | +0.0078 | −0.004 | 0 | 1 | 0 | 0 |
| #1 + #3 + #4 vs HD | −0.0025 | −0.091 | 0 | 2 | 1 | 0 |
| Add #2 to #1 + #4 | +0.0088 | −0.410 | 8 | 11 | 14 | 126 |
| #1 + #2 + #4 vs HD | −0.0016 | −0.411 | 9 | 12 | 14 | 127 |

Adaptive restarts moved boundaries in 165 videos. In the other 18, the fixed and adaptive encodes matched byte counts and all frame measurements exactly. Five of the eight losses of at least 0.1 dB and 11 of the 14 half-second dips were outside the pilot. All eight lost luma SSIM too. The only gaming video with a clip loss of at least 0.1 dB was the original outlier. Other losses occurred in lyric videos, sports, animation, live music, a cover song and a vlog.

| Adding #2 | Clip Δ PSNR | Worst 15-frame Δ | Start frame | Change in matched savings |
| --- | ---: | ---: | ---: | ---: |
| Gaming_1080P-66d2 | −0.410 | −2.386 | 30 | −3.93 pp |
| LyricVideo_720P-47a9 | −0.218 | −0.604 | 30 | −1.39 pp |
| Sports_720P-50cf | −0.174 | −0.513 | 29 | −1.53 pp |
| Animation_720P-7b29 | −0.155 | −0.737 | 30 | −0.08 pp |

**Frame roles explain much of the variation.** The [player](../../../../decoder.go) uses steps of 18 for keyframes, 21 for forward anchors, 26 for midpoints and 29 for the other intermediate frames at q26. Moving restarts changes which source frames get finer quantization. Of 925 frames losing at least 1 dB, 823 moved to a coarser step. Another 1,037 frames gained at least 1 dB. Comparing each version’s own highest-error tenth of frames, 20 clips lost at least 0.1 dB and 21 gained that much. The mean change for this tenth was −0.0026 dB. These measurements show redistribution of error as well as specific sustained regressions.

**The gaming case is unusually severe.** Its groups changed from 30 / 30 / 17 to 17 / 30 / 30. In the nearly static snowy scene, the original schedule refreshed the image at frame 30. The adaptive schedule waited until the camera moved at frame 47. Frames 30–46 each lost more than 2.2 dB despite several different frame roles. The mean absolute change in source luma was 0.41 levels per frame over that interval and jumped to 30.36 at frame 47. The file saved 63,426 bytes. Its own worst tenth changed by only −0.010 dB because much of the damage affected previously high-quality frames.

We independently decoded both schedules with the unchanged four-worker player and ran FFmpeg libvmaf 2.3.0 on every clip losing at least 0.2 dB. On [Gaming_1080P-66d2](spotchecks/Gaming_1080P-66d2.csv), VMAF fell 0.38 over the clip and 1.44 over frames 30–44. On [LyricVideo_720P-47a9](spotchecks/LyricVideo_720P-47a9.csv), it fell 0.31 overall and 0.30 over frames 30–44. This selected check cannot estimate average perceptual impact on the corpus.

## Alternatives with fixed restarts

The [ten isolated trials](../README.md) identified two options with small individual losses. We tried each separately on top of #1 + #4. All gains in this table are relative to that fixed-restart baseline on the same 48 pilot clips.

| Addition | Savings vs MPEG-1 | Gain (pp) | Improved / 48 | Worst clip Δ PSNR | Worst 15-frame Δ | Bytes saved |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| #2 Adaptive restarts | 19.83% | +0.635 | 29 | −0.410 | −2.386 | 1,250,156 |
| #3 Separate motion candidates | 19.59% | +0.400 | 42 | −0.001 | −0.017 | 213,680 |
| #5 Hadamard ranking | 19.33% | +0.137 | 40 | −0.002 | −0.043 | 25,222 |

We extended #3 to the other 135 videos after seeing the pilot. It improved matched savings on 119 of those 135 and 161 of 183 overall. Across the full review it increased savings by 0.322 points, reduced actual size on 136 clips and improved both size and PSNR on 123 clips. The largest incremental losses were 0.0042 dB over a clip and 0.0872 dB over 15 frames. #5 stayed on the pilot.

Relative to the original HD build, #1 + #3 + #4 improved matched savings on 173 videos and reached 20% savings on 136. The full combination did have one half-second loss of 0.506 dB on LyricVideo_1080P-63d4 starting at frame 15. The same interval had already lost 0.421 dB under #1 + #4. That video’s whole-clip PSNR rose 0.016 dB when adding #3.

The incremental CPU increase for #3 was 5.1% versus #1 + #4, compared with 0.3% for #2. The #3 and #5 measurements came from separate, concurrent follow-up runs. Treat timing ratios as approximate. The quality and byte counts come from the decoded outputs and do not depend on timing.

## Method and replay

We reused the [locked windows](../../../ugc/windows.csv) on all eligible review sources. Each 2–4 second excerpt is progressive 30 fps YUV420, previously compressed and opaque. The 55 reserved sources remain separate. These findings cover one operating point. Frame numbers start at zero within each clip. A half-second is any 15 consecutive frames, with PSNR computed from their summed error. We average luma SSIM over non-overlapping 8×8 blocks with population moments, K1 = 0.01, K2 = 0.03 and range 255. The optional VMAF check also records libvmaf’s separate float SSIM feature.

All input sizes, source hashes, raw SHA-256 values, dimensions and lengths were checked. The HD control reproduced all [183 archived outputs](../../anchor/full/points.json) in bytes, squared error and luma squared error. The 48 adaptive outputs reproduced the [combination pilot](../combined/points.json). The summed frame errors were checked against the independently accumulated clip totals. We measured 490 additional MPEG-1 points. Both B-frame modes had exact or adjacent-quantizer matches under the [existing protocol](../../../ugc/protocol.md). We used the smaller interpolated byte estimate. The HD control, #1 + #4 and #1 + #2 + #4 were interleaved on a Ryzen 7 5700U with one Go scheduler thread per encode and up to 16 simultaneous Pata jobs in the main queue. Encoding CPU includes scheduling. Concurrent work makes small timing differences unreliable. This is a quality study and does not measure playback latency.

[Summary](summary.csv) · [Distributions](distribution.csv) · [Clip scores](scores.csv) · [Paired differences](changes.csv) · [Frame role changes](steps.csv) · [Measurements](points.json)

In the archive, `fixed` is #1 + #4 and `combined` adds #2. The variants `fixed_directions` and `fixed_satd` add #3 and #5 respectively to `fixed`. Frame triples contain total squared error, luma squared error and block luma SSIM in millionths. The interactive report includes frame plots and the 135 additional clips as a separate selection. From the module root, reproduce all tables without media.
