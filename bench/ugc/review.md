# Pata compression review

This historical review keeps its original 40% threshold. The [current compression review](../hd/review/README.md) tracks the revised goal of 20% fewer total bytes at matched YUV PSNR.

**Pata saved an estimated 4.16% in total video bytes against MPEG-1 at matched YUV PSNR.** The median saving was 13.85%. Of 183 clips, 133 were smaller and 11 saved at least 40%. Only one of the 33 gaming clips reached that target.

Pata used 457,978,227 bytes against an estimated 477,868,939 bytes for MPEG-1. The 40% goal would put Pata at 286.72 MB on this workload. Reaching it would require cutting another **37.39% of Pata's current bytes** at the same quality.

[Browse the data](scores.csv) · [All categories](summary.csv) · [Interactive report instructions](README.md#reproduce) · [Source audit](README.md) · [Frozen protocol](protocol.md)

## What we measured

We audited 239 different videos from 221 credited creator names. We kept 55 out of codec testing and recorded one unsupported width. We used the remaining 183 videos from 170 creator names at their actual dimensions, with 16,214 frames across 12 categories. The review used a single continuous 2–4 second window per source. Of those windows, 174 ended with a partial group.

All 183 target scores fell within measured MPEG-1 brackets. The [full archive](points.json) contains all 1,001 MPEG-1 trials, Pata measurements and decoded input hashes. Each codec received identical pixels and independent group boundaries. We used the current Go encoder with its default 30-frame group limit, a fixed quantizer and its existing lookup tables. The review did not change the codec.

| Set | Clips | Smaller | Saved ≥40% | Total saving | Median saving |
|---|---:|---:|---:|---:|---:|
| All | 183 | 133 | 11 | +4.16% | +13.85% |
| 720 lines | 99 | 69 | 3 | +1.05% | +12.96% |
| 1080 lines | 84 | 64 | 8 | +5.86% | +15.14% |
| Gaming | 33 | 21 | 1 | +3.12% | +5.78% |
| Animation | 28 | 22 | 3 | +9.28% | +17.81% |
| Sports | 11 | 6 | 0 | −3.39% | +10.95% |
| Vlog | 13 | 3 | 0 | −9.18% | −6.77% |

Positive means smaller Pata files. The resolution rows and category rows are separate views of the same data. The selection favors gaming and animation. It cannot establish a universal saving across games. Mean Pata PSNR was 39.03 dB. PSNR matching does not establish perceptual equivalence.

## Where Pata loses bytes

The strongest pattern in the planned breakdown was frame-to-frame change. We ranked full clips by mean RMS change in 64×36 grayscale previews and divided them into four groups before summing the encoded window sizes. This measure also responds to cuts, camera movement, flashing and noise.

| Temporal change | Clips | Pata MB | MPEG-1 estimated MB | Total saving | Smaller |
|---|---:|---:|---:|---:|---:|
| Lowest quarter | 45 | 33.36 | 43.68 | +23.62% | 43 |
| Second | 46 | 68.16 | 81.44 | +16.30% | 42 |
| Third | 46 | 130.59 | 139.82 | +6.60% | 35 |
| Highest quarter | 46 | 225.86 | 212.92 | −6.08% | 13 |

The highest-change quarter alone accounted for 44.6% of MPEG-1 bytes and cost Pata an extra 12.94 MB. None of those 46 clips reached the 40% target. Spatial detail showed a less consistent pattern, with total savings of +10.74%, +1.45%, +7.85% and −1.53% in ascending order.

As a secondary check, we split each subgroup at its own median temporal change. The direction persisted across both heights and the two most relevant categories.

| Subgroup | Lower-change half | Higher-change half |
|---|---:|---:|
| 720 lines | +19.25% | −5.02% |
| 1080 lines | +18.66% | +1.17% |
| Gaming | +8.28% | −0.82% |
| Animation | +20.87% | +4.55% |
| Raw 30 fps control | +14.58% | −2.14% |

This association makes prediction and residual coding useful places to investigate. The test does not identify a causal algorithm or prove a resolution threshold. One controlled experiment would hold the bitstream, quantizer, inputs and decoder fixed, then compare the shipped whole-tile motion search with a more thorough encoder search. Measure residual bytes, motion bytes and distortion separately. A second ablation could test the already supported quadrant overrides.

## How sensitive is the result?

**Source version.** All H.264 inputs in this edition are 30 fps. Only 43 of the 239 original headers report 30 fps. We reran all 36 eligible same-cadence review windows on raw YUV, checking every cluster CRC and timestamp. All 3,100 frames were accounted for. These 36 cases were selected by cadence and eligibility, so compare the same IDs across editions.

| Same 36 windows | Pata MB | MPEG-1 estimated MB | Total saving | Median saving |
|---|---:|---:|---:|---:|
| H.264 CRF 10 source | 137.30 | 137.26 | −0.03% | +11.91% |
| Raw source | 137.78 | 137.68 | −0.07% | +11.57% |

Two clips switched winner. Prior H.264 encoding had little effect on the **combined difference on these 36 clips**. This control leaves the effect of cadence conversion on the other material unresolved. It also shows why subtracting the raw subset result from the 183-clip result would overstate the effect of source compression. See [control scores](control.csv), [raw trials](control.json) and [additional checks](diagnostics.csv).

**Reference selection.** The primary rule interpolates log bytes within each MPEG B-frame configuration, then picks the smaller valid estimate. Choosing the measured file with the smallest PSNR error instead gives 10.56% savings with a mean absolute mismatch of 0.136 dB. That rule selected two B-frames 94 times versus 24 under the size-based rule. It can select a substantially larger file for a marginally closer quality score. The choice matters even though both methods fall well short of 40%.

Taking the smaller and larger actual file sizes at the selected brackets yields −1.92% and +10.58%. Those endpoints have unequal quality and are a sensitivity check only. The small aggregate win should be treated as an estimate. Separate checks on NewsClip_720P-5564 and Animation_1080P-3d67 reproduced byte counts with the CLI and matched Go PSNR within 0.000001 dB using FFmpeg's PSNR filter for all six Pata and MPEG measurements.

**Sample mix.** Removing any one creator leaves savings between 3.78% and 4.74%. A 5,000-draw creator bootstrap gives a central 95% range of 0.92% to 7.54%. Giving categories equal weight produces 7.56%. These checks describe variation within this selected collection. They do not cover encoder choices, interpolation error or missing classes of video.

## What the earlier 40% meant

The earlier headline overstated storage savings by using a development-set median. The 32 original inputs are intact. All 32 matched their archived raw SHA-256 hashes. The old research files totaled **29,289,756 bytes** against **40,087,713** for MPEG-1. A 40% reduction in that total would require at most 24,052,627 bytes.

| Original 32 research cases | Total saving | Median clip saving |
|---|---:|---:|
| Original measured MPEG-1 outputs | 26.94% | 40.40% |
| Recomputed using matched estimates | 27.47% | 41.06% |

The median describes a typical case in this set. A 50 KB file and a 5 MB file have the same influence on it. The total weights cases by reference bytes. In the historical run, the four interface cases saved 60.10% together but represented just 1.30% of the MPEG bytes. The eight cases labeled Native HD accounted for 54.99% of the reference bytes and saved 26.32% together.

The [historical records](historical.csv) include the original test hashes, corresponding later-excerpt hashes, sizes and PSNR. The [130 archived MPEG-1 trials](historical-mpeg.csv) bracket all 32 target scores. Recomputing the estimate changes pooled savings by about half a percentage point. Reference selection alone does little to explain the historical headline.

The table-training archive names later excerpts from 28 of the 32 cases. Comparing raw frames within each same-name pair found two distinct exact overlaps, a solid black frame in Fade and a frame in Platformer. Most of the concern is shared material and repeated development decisions. This check does not quantify how much the trained tables benefited. The original set also contains upscales, synthetic effects and related titles.

There was a separate implementation regression. In the [paired encoder audit](../encoder-audit.md), the Go implementation at the same per-clip quantizer used 17.08% more bytes than the research build and lost 0.52 dB on average. That result holds without any MPEG comparison. On the 23 AOM excerpts, changing resolution from native HD to 180p changed the sign of the comparison. Both used 24-frame groups. All 23 compact cases reproduced their recorded sizes and PSNR at both worker counts. Keep those numbers attached to that specific encoder, dataset, resolution and grouping.

## What to keep and what to retest

| Evidence | Decision |
|---|---|
| Byte-identical output, exact alpha checks, frame order, error handling, worker equivalence | Keep these as correctness tests. They make no claim about storage savings. |
| Go source decision counts, buffer sizes, per-machine decoding timings | Keep their stated scope. Remeasure timings on the new workload before drawing performance conclusions. This run measured compression and distortion. |
| Compression wins and losses from the 32 development cases | Treat them as hypotheses. Reopen high-impact choices with paired ablations on the same inputs. |
| Standalone Go regression | First compare encoder decisions the current decoder already supports. Test the motion search, split prediction, transform choice and band placement separately, keeping the decoder and all other choices fixed. The old paired comparison cannot attribute the loss to a single feature. |
| Goal of 40% fewer bytes than MPEG-1 | Keep it as a target. Evaluate a frozen candidate once on the reserved sources. Establish perceptual quality and timing separately before making a player-level claim. |

For the next experiment, retain the whole review split and publish the change in byte totals and per-source PSNR against this exact baseline. Use the same excerpts at multiple heights to study scaling. The current 720p and 1080p populations contain different material. Keep future clean game exports, native 60 fps footage and transparent layers in separately reported strata. A larger sample from the same transcoded distribution cannot fill those gaps.
