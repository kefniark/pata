# Forward reference prediction on HD video

Historical measurements. See the [current encoder review](../../hd/review/README.md).

The [full 183-video review](full/README.md) follows this pilot. The tables below use the two-candidate control as HD.

On the 48 pilot windows, the control saved **15.47%** against MPEG-1 at matched YUV PSNR. Wider anchor search and table-aware pricing together reached **17.73%** across the same 48 windows. All 48 improved on that metric, with gains ranging from 0.005 to 5.82 percentage points. Dropping any one source left the overall gain between 2.14 and 2.32 points.

| Encoder | Saving vs MPEG-1 | Gain in points | Improved | Actual bytes | Mean PSNR |
| --- | ---: | ---: | ---: | ---: | ---: |
| Two-candidate HD | 15.47% | — | — | 89,491,582 | 39.628 dB |
| Eight local rechecks on anchors | 15.69% | +0.21 | 36 | 89,418,232 | 39.638 dB |
| Wider anchor search | 17.10% | +1.63 | 43 | 88,007,098 | 39.639 dB |
| Table-aware pricing | 16.15% | +0.68 | 45 | 88,100,680 | 39.606 dB |
| Both changes | 17.73% | +2.26 | 48 | 86,677,274 | 39.617 dB |

The joint gain was within 0.05 points of the sum of the individual gains. At q26 the combined files used **3.15% fewer bytes** in total. Forty-six files shrank, one was unchanged and one grew by 266 bytes. Mean PSNR fell 0.012 dB. Vlog_1080P-21f5 had the largest quality drop, 0.361 dB, and accounted for 527,884 of the 2,814,308 bytes saved.

| Matched comparison | Windows | Two-candidate HD | Wider search | Both changes |
| --- | ---: | ---: | ---: | ---: |
| 720 lines | 24 | 17.47% | 19.10% | 19.61% |
| 1080 lines | 24 | 14.18% | 15.81% | 16.51% |
| Least motion | 12 | 33.15% | 33.30% | 33.85% |
| Most motion | 12 | 9.75% | 11.67% | 12.36% |
| Gaming | 4 | 14.20% | 16.38% | 17.22% |
| Sports | 4 | −1.63% | −0.16% | −0.04% |

The pilot used a 25% target. The current target is 20% across the full review. The combined trial reached that threshold on 32 windows, up from 31. It beat MPEG-1 on 45, unchanged from HD. These are review results on the balanced 48. Each category has only four windows. The [183-window comparison](../hd/full/README.md) used the earlier eight-candidate build.

## Where the gain came from

**Most of the improvement happens on the anchors themselves.** Wider search reduced modeled anchor bytes by 3.43% and dependent-frame bytes by 0.39%. The additional motion deltas cost about 278 kB. Anchor coefficients fell by 1,628 kB, including 1,257 kB from the low and middle frequencies. After flags, about 1,339 kB of the total 1,484 kB saving came from anchors. All 12 high-motion windows improved with wider search alone.

Table-aware pricing helped dependent pictures more, reducing their modeled bytes by 2.22%. Combining both methods reduced the anchor cost by 4.76% and the cost of dependent pictures by 2.48%. Evaluating more local candidates on anchors saved only 0.08% of actual file bytes and increased traced CPU by about 16%. Keep the two-candidate recheck.

## CPU cost and recommendation

The timing comparison uses the first complete group of each of the same 48 windows. These 1,440 frames per encoder were measured without counters.

| Encoder | Total encoding CPU | Relative to earlier HD | Relative to two-candidate HD |
| --- | ---: | ---: | ---: |
| Earlier eight-candidate HD | 587.7 s | — | 40.6% more |
| Two-candidate HD | 418.1 s | 28.9% less | — |
| Wider search and table-aware pricing | 448.7 s | 23.6% less | 7.3% more |

The combined encoder used less CPU than the earlier build on 47 of 48 windows, and more than the two-candidate control on 39 of 48. This preserves much of the speed improvement while reducing bytes at matched quality. The [full review](full/README.md) checked transfer to the other 135 videos and inspected quality losses. The experimental HD build now uses both changes. The default codec and decoder are unchanged.

## What changed

The control used the two-candidate recheck. It keeps the extended motion search, adaptive estimates and bounded trellis. Expensive tiles rank the eligible half-pixel neighbors using SIMD luma absolute differences plus the motion cost. Only the best two get the full transform and residual search. The earlier eight-candidate overlay remains available to reproduce the [original HD](../../hd/README.md#earlier-eight-candidate-results), [partition](../partition/README.md) and [encoder cost](../budget/README.md) studies.

All pilot trials start from this control. Each retains the same 16×16 motion tiles, 8×8 transform, group limit of 30, unpadded final group, q26, entropy syntax and four-buffer reference schedule. Decoder source files and packet format stay unchanged. The experiments add no user settings.

- **Wider search** adds a separate motion search on forward anchors when the winning cost after the normal search exceeds 40 times the per-bit penalty. A 15×15 grid spans −56 to +56 pixels in steps of eight, sampling every fourth luma row. The best point is rescored with every row and refined at steps of four, two, one and half a pixel. The final displacement stays within ±63.5 pixels per axis. A new candidate must beat the original winner using full residual and motion costs. This explores more of the existing motion range. The search samples a grid and can miss the global minimum.
- **Eight anchor rechecks** run all eligible neighboring vectors through the full cost calculation on forward anchors. Intermediate pictures keep two rechecks. Comparing this trial with wider search separates the value of extra local precision from finding another motion vector farther away.
- **Table-aware estimates** apply the [existing entropy pricing experiment](../budget/statistical/README.md) to the new baseline. The encoder prices possible coefficient symbols using the 32 allowed prefix tables and binary magnitude tails. This trial affects all picture types.
- **Wide + table-aware** uses both changes. We added this comparison after the first individual results to measure overlap on the same windows. The full review reports the independent check on additional windows.

## Interpreting the measurements

The [paired protocol](../../ugc/protocol.md) uses one complete 2–4 second window per source. Each of 12 categories contributes two 720-line and two 1080-line samples. The motion quarters rank the balanced 48 using the existing [source audit](../../ugc/audit.csv). These are previously compressed opaque 30 fps videos at one quality setting. No reserved clips were used.

Each run checks the raw window SHA-256, decodes every encoded group and measures squared error over the visible YUV420 samples. The new HD control must reproduce the [previous shortlist trial](../budget/points.json) in bytes, squared error and luma error on every source. The [HD archive](../hd/full/points.json) and [earlier encoder study](../budget/points.json) supply MPEG-1 data for exactly these inputs and restart boundaries. Missing measurements use the same FFmpeg command. Every result requires adjacent quality brackets or an exact match for both zero and two B-frames. The smaller interpolated MPEG-1 size counts. A gain in points compares two savings percentages at each build's measured quality. Direct file reduction compares actual bytes at q26. PSNR alone cannot establish visual equivalence.

The [counters](../budget/trace/README.md) assign modeled bit costs to actual entropy operations. Anchor denotes a forward picture predicted from the past. Dependent denotes midpoint and leaf pictures. The latter can change when a new anchor affects reference pixels, motion seeds or coding contexts. Keyframe costs must agree exactly for the two motion-only trials. Some final anchors have no descendants. Totals include all pictures. Role percentages use their own baseline costs as denominators. Headers and the signed difference between modeled bits and the actual entropy stream are reported separately. The file sizes are measured directly.

All builds used for the full-window comparison include the same counters. Timings measure encoding process CPU with one Go scheduler thread per job. The initial four trials were interleaved in blocks of six sources with similar earlier encoding costs. Independent encodes ran concurrently. The combined trial ran later with different contention. The CPU ratios in the full-window CSVs are approximate. Exclude the combined row from speed conclusions because the load changed materially.

The [separate timing experiment](timing.csv) disables tracing and encodes the first 30 frames of every window with the earlier HD, two-candidate HD and combined builds. These pictures form one independent group in the complete encode. We rotate the order using a fixed random seed, submit each triple together and use 15 concurrent single-thread processes. The three inputs for each window must have identical hashes. The comparison uses summed encoding CPU over 1,440 frames per build. It will vary by machine and contention. Use the [earlier uninstrumented results](../budget/README.md) for the speedup of the two-candidate recheck. There is no playback speed comparison in this study.
