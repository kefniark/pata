# Refining motion after both searches

Historical measurements. See the [current encoder review](../../../../hd/review/README.md).

The [experimental HD encoder](README.md) crossed the 20% aggregate target with **20.60% savings against MPEG-1 at matched YUV PSNR**. This is a gain of **0.91 percentage points** over the [two-scale control](../README.md). The median saving rose from 30.09% to 30.48%. Actual Pata files shrank by **3,499,108 bytes (0.88%)** on 16,214 frames. Encoding CPU was approximately 5.6% higher. The decoder, format, frame roles and group boundaries are unchanged. This comparison did not benchmark playback speed.

| Selection | Videos | Two scales | Refined | Gain (points) | Improved |
| --- | ---: | ---: | ---: | ---: | ---: |
| All | 183 | 19.69% | 20.60% | +0.91 | 163 |
| Pilot | 48 | 20.84% | 22.43% | +1.59 | 44 |
| Outside pilot | 135 | 19.38% | 20.10% | +0.72 | 119 |
| 720p | 99 | 18.16% | 18.95% | +0.79 | 88 |
| 1080p | 84 | 20.55% | 21.52% | +0.98 | 75 |
| Highest motion quarter | 46 | 14.45% | 15.80% | +1.34 | 46 |
| Gaming | 33 | 16.16% | 17.50% | +1.34 | 32 |
| Sports | 11 | 13.33% | 14.42% | +1.10 | 11 |

“Improved” means higher matched savings than the control. 178 videos beat MPEG-1 and 143 individually saved at least 20%. Leaving out any one clip gave an incremental gain between 0.75 and 0.93 points.

### First 24 clips

| Trial | Savings vs MPEG-1 | Gain (points) | Direct file change | Mean PSNR change |
| --- | ---: | ---: | ---: | ---: |
| Two scales | 27.70% | +0.000 | +0.000% | +0.0000 dB |
| Final refinement | 27.92% | +0.224 | -0.150% | +0.0092 dB |
| Separate references | 28.18% | +0.486 | -0.686% | +0.0001 dB |
| Both | 28.41% | +0.711 | -0.796% | +0.0101 dB |

## Quality and sensitivity

Pata produced 393.01 MB against 494.99 MB of estimated MPEG-1 data. Holding the previous MPEG-1 total fixed at 493.74 MB gives 20.40% savings. Removing one video at a time gives 20.27–21.26% savings with quality matching. The target was met on the aggregate and on the 135 videos outside the pilot. Gaming, sports and 720p as a group still fall short.

Actual files shrank on 150 clips, with 144 also matching or improving YUV PSNR. Matched savings improved on 163 clips, tied on two and fell on 18. The largest drop was 0.74 percentage points on NewsClip_1080P-48ae. The largest file increase was 6,440 bytes on HowTo_720P-6791.

Mean YUV PSNR rose from 39.1370 to 39.1501 dB. Mean block luma SSIM rose from 0.94850 to 0.94870. The largest PSNR losses were 0.0069 dB over a whole clip, 0.0633 dB over a 15-frame interval and 0.3535 dB on any frame. Gaming and sports improved in whole-clip PSNR on every video.

We repeated three earlier problem cases with the unchanged four-worker player and FFmpeg libvmaf. The packet sizes matched the measured builds. These selected checks do not estimate average perceptual quality.

- [Gaming_1080P-66d2](spotchecks/Gaming_1080P-66d2.csv) saved 775,086 bytes. VMAF rose 0.042 overall and changed by −0.005 on frames 30–44. Even after the improvement the clip required 3.81% more bytes than matched MPEG-1.
- [LyricVideo_1080P-63d4](spotchecks/LyricVideo_1080P-63d4.csv) lost 0.020 VMAF overall. Frames 17–31 gained 1.11 dB in YUV PSNR but lost 0.185 VMAF.
- [LyricVideo_720P-47a9](spotchecks/LyricVideo_720P-47a9.csv) gained 0.025 VMAF overall and lost 0.011 over frames 30–44.

The review used the combined prototype. The experimental HD overlay shares the two refinement loops and removes unused grid code. Re-encoding all 24 first-stage clips with this cleaned-up implementation reproduced the byte counts, frame errors and luma SSIM exactly. The unit tests compare the SIMD transform with a scalar calculation and exercise the longer future search in uneven groups.

## What changed

The [two-scale encoder](../README.md) used a full-resolution search and a grid of luma averages. On intermediate pictures it compared the past and future grid matches at their initial positions and refined one of them. A promising match a few pixels away could lose at that first comparison. Also, the local check of half-pixel neighbors ran before either wide search. The best wide match therefore missed that check.

1. Separate reference searches extend the intermediate grid radius from 36 to 60 pixels, the existing radius for forward anchors. Each reference gets its own refinement down to half pixels. Both results compete using Pata’s existing cost estimate for motion, residuals and distortion. The transmitted vector still follows the same sign and scale conventions.
2. Final refinement runs the existing two local rechecks after both wide searches. A SIMD 4×4 Hadamard transform ranks each neighbor by the sum of absolute transformed luma differences. This rewards residuals concentrated in a few coefficients. Only two neighbors proceed to full quantization.

The pilot measured each change on the first 24 videos in the previously defined balanced split. Each row represents a set of related changes, so the study cannot separate the effect of search radius from independent refinement, or ranking from order. The combined trial covers all 183 review videos. The 135 outside the pilot were used in previous HD studies. The 55 reserved videos remain untouched.
