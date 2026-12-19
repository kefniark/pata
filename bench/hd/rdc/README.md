# Single-worker decode cost and encoder decisions

The motion experiment adds one estimated bit to the cost of rendering a tile and two more for a bidirectional blend. A true skip avoids both charges. These are preferences in the encoder search. No extra bits are written. PATA v1, the Go SIMD decoder, 89 decoder decisions, group boundaries and q26 all stay the same.

## Paired playback

| Review sample | Encoder | CPU ms/frame | CPU saved | Faster clips | Actual Pata bytes | Mean PSNR change | Saving vs matched MPEG-1 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 24 short | HD | 3.646 | — | — | 17,487,232 | — | 12.74% |
| 24 short | Motion | 3.343 | 8.32% | 23/24 | 17,489,678 | −0.029 dB | 12.55% |
| 24 short, repeat | HD | 3.640 | — | — | 17,487,232 | — | 12.74% |
| 24 short, repeat | Motion plus AC cost | 3.327 | 8.60% | 21/24 | 17,699,700 | +0.036 dB | 12.43% |
| 24 longer | HD | 3.005 | — | — | 34,924,192 | — | 22.70% |
| 24 longer | Motion | 2.655 | 11.66% | 23/24 | 34,953,628 | −0.018 dB | 22.51% |

The two longer trials saved 11.62% and 11.70% CPU. The 720p clips saved 9.56% and the 1080p clips saved 13.04%. The six largest files saved 1.16% and the other 18 saved 21.05%. Gaming saved 2.65% on the short set and 2.75% on the longer set, with only two gaming videos per set.

The [full review](../review/README.md) measured 20.43% savings for motion-only and 20.60% for the [refinement control](../../archive/ideas/scale/refine/README.md). The HD overlay now uses motion-only. In this table HD denotes the earlier control.

**Why the difference between clips?** On the short pilot the motion change reduced blended predictions by 67.55% and rendered tiles by 27.38%. The six largest baseline packets accounted for 73% of all coefficient events. Their rendered tile count fell only 1.29% and their coefficient count fell 0.03%. Those six saved 0.78% CPU, compared with 16.00% on the other 18. All clips count in the overall results. The size split is a diagnostic chosen after measuring.

The [frame errors](frames.csv) show a local quality tradeoff. Motion lost more than 0.5 dB on 15 of 2,652 frames. Fourteen came from LyricVideo_1080P-63d4 and one from Animation_1080P-58d3. The largest loss was 0.590 dB. PSNR measures squared error and does not establish perceptual equivalence.

## Screening the alternatives

The [initial measurements](trials.csv) ran eight single-worker processes simultaneously. The table gives the change relative to the concurrent HD control, which averaged 4.701 ms/frame. The paired runs above use two processes and the earlier playback protocol. Compare within each experiment because CPU clocks and contention vary.

| Change | CPU saved | Byte change | Mean PSNR change |
| --- | ---: | ---: | ---: |
| Motion only | 5.61% | +0.014% | −0.029 dB |
| All eight eligible local motion neighbors in place of the two shortlisted ones | −0.65% | +0.016% | +0.011 dB |
| Literal magnitude suffix | 3.41% | +2.831% | Identical pixels |
| Combined cost at original rate weight | 15.16% | −9.029% | −0.620 dB |
| Combined cost interpolated to original PSNR | 8.35% | +1.296% | Matched on 24 clips |
| Motion interpolated to original PSNR | 5.71% | +0.257% | Matched on 23 clips |

The combined cost charges one unit per nonzero, five for a full inverse transform, four for rendering, eight more for a blend and four if either vector component is odd. The lighter combination uses the motion-only prices plus two units per full transform and a rate weight of 0.92. The additional 0.28 percentage points of speed in separate paired runs offer little evidence for keeping the extra transform penalty.

The literal prototype moves the first suffix bit of nonzero magnitudes to the literal state for runs, levels, motion and DC. Search pricing stays frozen to isolate packing. One- and four-worker decoded YUV hashes matched HD on all 720 frames. The incompatible experimental marker is 05. Decoder decisions stayed at 89 and body tokens fell from 5,767 to 5,742. The file penalty rules this out.

## Measurement and reproduction

- The [pilot](../../overview/README.md) uses 30 frames per clip. The [additional windows](../../archive/hd/balance/README.md) cover 1,932 frames from other creators. Both are opaque HD review samples with 12 categories and two resolutions. Raw inputs and baseline packets matched stored SHA-256 hashes. The holdout set was untouched.
- The matched Pata estimates bracket the original YUV PSNR per clip using rate weights of 1, 0.69 and 0.48 for combined cost, or 1 and 0.88 for motion. Interpolate log bytes and linear CPU. Sports_720P-50cf was above the target at both motion weights and was omitted only from that estimate. These estimates do not represent a single shipping preset.
- For actual encodes, match MPEG-1 independently to each stream's PSNR. Interpolate log bytes between adjacent quantizers in each B-frame mode and take the smaller estimate. Use the [pilot curves](../../overview/search.csv) with [two added q8 points and q9 controls](extra.csv). The [longer curves](curves.csv) extend the prior review by one point for NewsClip_720P-5564. FFmpeg 7.0.2 reproduced the adjacent archived points before extension. Savings use sums of bytes.
- Go 1.27.4, Ryzen 7 5700U, one worker, resident input, YUV output. [cmd/measure](../../cmd/measure/main.go) verifies YUV squared error before five warm passes. Average each clip's two trial medians with equal clip weights. Paired trials swap logical CPUs 0 and 8 and reverse clip order. The screening run rotates eight physical cores across clips and shifts by four cores in trial two. See the [motion](motion-paired.csv), [light](light-paired.csv) and [long](motion-long.csv) trials.
- [Short](clips.csv) and [long](longmotion.csv) encodes include packet SHA-256. The separate counts overlay records rendered tiles, blends, odd vectors, full transforms, DC-only transforms and coefficient events in that order. It is a serial diagnostic only. Timings use uninstrumented decoders.

Recompute the comparison with `python3 bench/hd/rdc/report.py`. The original [control measurements](control.csv) remain available.
