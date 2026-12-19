# HD encoding cost and compression

Historical measurements. See the [current encoder review](../../hd/review/README.md).

This study uses the [earlier eight-candidate encoder](../../hd/README.md#earlier-eight-candidate-results) as its control. The two-candidate recheck became the control for the [full review](../anchor/full/README.md). See the [forward-anchor comparison](../anchor/README.md) for the follow-up.

On the same 48 windows, limiting the final motion recheck to two candidates saved **28.7% of encoder CPU** and cost **0.35 percentage points** of savings against MPEG-1. That is the strongest speed tradeoff in this study. For compression, pricing coefficients with the existing tables improved matched savings on **44 of 48** clips. Moving restarts improved 30 of 48 when both codecs used the new boundaries.

The original study used a 25% target and a 30% stretch goal. No variant reached the current target of 20% total savings. The baseline median was 29.52%, but the total was 15.82%. The largest videos carry more weight in total bytes. The [183-source reference](../hd/full/README.md) remains 15.56% for fixed HD. All new results below cover the balanced 48 only.

## Results

Positive file and CPU reductions mean smaller files and less encoding work than HD. The saving against MPEG-1 incorporates quality differences. The direct file comparison uses q26 for both Pata builds. The first four variations each remove one component.

| Trial | Saving vs MPEG-1 | Gain in points | File reduction | Mean PSNR change | CPU reduction |
| --- | ---: | ---: | ---: | ---: | ---: |
| HD baseline | 15.82% | — | — | — | — |
| Basic search | 14.72% | −1.11 | −1.20% | −0.005 dB | 6.9% |
| Fixed bit estimates | 15.00% | −0.83 | 6.67% | −0.325 dB | −2.3% |
| Greedy quantization | 13.73% | −2.10 | 2.19% | −0.238 dB | 17.0% |
| No final recheck | 14.13% | −1.69 | −0.60% | −0.067 dB | 43.9% |
| Temporal allocation | 16.46% | +0.64 | −2.94% | +0.321 dB | ~0% |
| Table-aware estimates | 16.42% | +0.60 | 1.48% | −0.023 dB | 1.5% |
| Adaptive restarts, same boundaries for both | 16.54% | +0.71 | 1.54% | +0.007 dB | −0.8% |
| Adaptive restarts, MPEG-1 unchanged | 17.32% | +1.50 | 1.54% | +0.007 dB | −0.8% |
| Two-candidate recheck | 15.47% | −0.35 | −0.04% | −0.016 dB | 28.7% |
| Two candidates with temporal allocation | 16.14% | +0.32 | −2.94% | +0.302 dB | 28.4% |

The uninstrumented HD control used 89,451,818 bytes at 39.644 dB mean YUV PSNR. All trials used the same decoder. The two adaptive rows describe one Pata encode compared against two MPEG-1 schedules. Small timing changes are within the uncertainty of this run.

### Decisions

- **Test the two-candidate recheck as the next speed baseline.** It used less encoder CPU on all 48 windows. The median CPU reduction was 26.9%. Leaving any one source out put the matched loss between 0.31 and 0.36 points. Retain the initial extended search, adaptive prices and trellis. Replacing the trellis with greedy choices lost 2.10 points and improved only two windows.
- **Prefer the table-aware estimate for further compression tests.** It reduced total bytes by 1,325,470. The matched gain stayed between 0.49 and 0.65 points when any one window was removed. Verify visual quality on the largest PSNR losses before promotion. Vlog_1080P-21f5 lost 0.38 dB.
- **Keep scheduling experimental.** Boundaries changed in 43 windows. Both codecs benefited from moving them, which accounts for much of the apparent improvement against a fixed MPEG-1 run. When both restart together, savings at 720 lines rose from 17.83% to 19.15% and at 1080 lines from 14.52% to 14.84%. This offline policy depends on knowing the input length.
- **Defer temporal weighting.** It raised PSNR but increased total bytes. The combination with two-candidate rechecking improved the aggregate by 0.32 points, yet improved only 19 of 48 windows. HowTo_720P-21c6 lost 12.90 points. The tradeoff is too uneven to make it a default.

### Where the bytes go

The instrumented HD encoder reproduced every archived packet size and squared error. Modeled costs as a share of all bytes were 13.15% DC, 41.32% low frequencies, 29.26% middle frequencies and 4.51% high frequencies. Those coefficient events account for **88.25%**. Signed motion deltas used 5.76%, flags about 5.96%, and headers plus band fields 0.025%. Fitting a free static table to each existing joint-symbol context would recover at most **1.46%** of the total file size in modeled bits. That estimate excludes any change to prediction or symbol definitions.

| Frame role | Frames | Share of total | Modeled bytes per frame |
| --- | ---: | ---: | ---: |
| Key | 166 | 14.93% | 80,437 |
| Forward anchor | 1,163 | 43.60% | 33,537 |
| Midpoint | 1,027 | 20.09% | 17,497 |
| Leaf | 2,029 | 21.35% | 9,414 |

The highest motion quarter spends 89.72% of bytes on coefficients. In that quarter, 55.48% of inter tiles carry residuals, compared with 6.25% in the lowest motion quarter. Keyframes account for 10.18% of bytes in the highest motion quarter and 52.99% in the lowest. Shrinking motion fields alone has limited potential.

The next compression question is whether a better **forward-anchor prediction** can reduce low and middle frequency residuals on high-motion clips. The current encoder already spends 43.60% of all bytes on those anchor pictures. A useful first test would compare its chosen motion with a wider search on the same reference pictures, measuring both anchor and dependent-frame bytes. This would measure how much additional search helps with the current decoder.

## How the experiments work

The experiments used the same 80-decision player with 5,236 function-body tokens. No packet fields, lookup tables, decoder source, public settings or defaults change. All trials use pure Go with standard-library SIMD. The source archive contains measurements and scripts. Video files and generated binaries stay outside version control.

### Four independent removals

Each trial starts with the complete [HD encoder](../../hd/README.md). A change measures the contribution of that feature in the presence of the other three. Their effects can interact, so the measured changes do not add up to the full difference from the earlier layout build.

- Basic motion search ignores the previous anchor seed and removes diagonal displacements from the coarse and whole-pixel searches. It preserves the final subpixel search. The existing encoder still maintains the seed buffer.
- Fixed bit estimates start every group with the baseline's empty histogram priors and leave the estimates frozen. The actual writer still learns probabilities. This measures the value of learning during encoding relative to those priors. A separately trained static predictor might do better.
- Greedy quantization retains the transform, learned symbol prices and bit penalty. It immediately accepts a nearest level if the estimated cost of the complete block falls, including the change to the previous end flag. It cannot revise that level or skip it later to find a cheaper path.
- No half-pixel recheck drops the final eight-neighbor search with full transform and coefficient costs. The initial SIMD search still tests half-pixel displacement.

### Three encoder experiments

[Temporal allocation](temporal/README.md) estimates which tiles will be reused, propagates that credit backward through the group and adjusts how much error justifies spending a bit. [Table-aware estimates](statistical/README.md) use the available 32 prefix tables and the writer's binary tail structure to price quantization choices. Each change runs independently against HD.

Adaptive restarts move the boundaries between groups. The decoder derives its internal reference order from the frame count, so changing the spacing of anchors inside a full group would require another decoder. The trial uses dynamic programming over each complete excerpt. It preserves the minimum number of groups for a 30-frame limit and never drops, duplicates or pads a frame. Every restart after the first incurs the mean of two clipped luma gradients minus the clipped change from the previous frame, sampled every eight pixels. A group also pays half a luma level for each unused position in its last four-frame interval. These are heuristic costs. The experiment has access to the entire excerpt, including its length. A streaming encoder would need a bounded lookahead policy.

One comparison holds the MPEG-1 files fixed at the original 30-frame boundaries. This isolates the adaptive encoder's effect. In the second comparison, MPEG-1 restarts at the exact same new frames as Pata. Both rows use the same Pata output. The gap between them shows how much the benchmark depends on where MPEG-1 is allowed to restart.

### Follow-up on encoding cost

After seeing the first CPU results we added two trials. Two-candidate rechecking ranks the same eligible neighboring vectors using the existing SIMD luma difference and a vector length penalty. Only the best two receive the full transform and trellis search. The final trial combines that change with temporal allocation. These follow-ups are exploratory. They use the same 48 windows and have no separate validation set in this study.

## Measurement details

The [48 original HD sources](../hd/points.json) cover 12 categories with two examples per height and category. The study uses all 4,385 frames, including short final groups, with 24 windows at 720 lines and 24 at 1080. The four motion groups rank these 48 sources using the pre-existing [audit](../../ugc/audit.csv). The samples are 2–4 seconds of previously compressed, opaque, 30 fps video. There is only one quality setting, q26. PSNR measures reconstruction error and cannot establish visual equivalence. No reserved sources were used.

Every raw window has the same SHA-256 as the [183-window HD review](../hd/full/README.md). The benchmark decodes the entire output and computes errors on visible Y, U and V samples. Both the ordinary HD run and the separate [instrumented run](trace/README.md) must reproduce archived bytes and squared errors for every window. The latter supplies the cost breakdown and is excluded from the timing comparison.

The [reference protocol](../../ugc/protocol.md) interpolates MPEG-1 log byte counts at the measured Pata PSNR between adjacent quantizers. Both zero and two B-frame configurations must bracket the target. The smaller valid estimate counts. We reuse measurements from the HD review only for identical windows and boundaries. Savings are one minus total Pata bytes divided by total estimated MPEG-1 bytes. Mean PSNR weights clips equally. A direct file reduction compares the actual q26 Pata bytes, including any associated quality change. Positive CPU reduction means less CPU. The leave-one-out range drops each window in turn from both variants. It tests sensitivity to one source, without implying statistical confidence.

The Linux runner measures process CPU around each group encode with one Go scheduler thread per process. Adaptive timing also includes boundary selection and regrouping. A separate decode with an empty callback precedes the quality check. One duplicate follow-up run on Sports_720P-2c06 produced identical file sizes. The archive uses its last timing. The [per-window CSV](scores.csv) includes these decode times as diagnostics. Independent jobs ran concurrently with varying contention. The first eight builds were interleaved in randomized order within blocks of six sources ordered by previous encoding cost. Scheduling and both follow-ups ran in concurrent queues. Large consistent differences are more informative than a few percent. These data do not establish playback speed relative to MPEG-1.
