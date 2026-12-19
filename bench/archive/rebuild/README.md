# One-pass Pata encoder

Historical measurements. See the [current encoder review](../../hd/review/README.md).

This experiment kept all three compression stages and made a single coding pass over the pictures.

## What changed

- **Temporal prediction.** Motion search uses SIMD sums of absolute differences, tests neighboring and median vectors, then refines at whole- and half-pixel offsets. The rate estimate accounts for the vector delta from the same predictor used in the stream.
- **Spatial coding.** Tile selection compares the motion winner, zero motion and the median vector across eligible prediction modes. It scores the four luma and two chroma blocks together. A candidate stops as soon as its accumulated cost cannot beat the winner. The encoder retains the winning coefficients, renders its prediction and reconstructs the reference with the decoder’s inverse transform.
- **Quantization.** The 8×8 transform estimates the squared-error reduction of each rounded coefficient. The charge for keeping it depends on its level and the preceding zero run. Empty blocks avoid the signaling cost. This replaces the preliminary encode, dependency graph, fitted prices and trellis. The fixed frame schedule still gives different steps to keys, anchors, midpoints and leaves.
- **Statistical coding.** Table selection counts eight joint symbols per context. Selectors 64–95 in the existing bank all use the same run and magnitude prefixes. Their tail costs are identical for a given event sequence, so the encoder can select the cheapest histogram without simulating alternate tails. The standard rANS packer and decoder handle the result.
- **What remains buffered.** The encoder still reads a group in display order, codes references first, and buffers symbolic events for table selection and reverse rANS emission. One pass does not mean a one-frame buffer. The encoder emits whole-tile motion and 8×8 transforms only.

## Results

**The one-pass encoder reduced bytes on 162 of 183 videos compared with the default.** It used 426.38 MB in total, down from 457.98 MB. Average YUV PSNR fell by 0.04 dB. Seventy-one videos got smaller at equal or higher PSNR. Six got larger and lost quality.

| Encoder | Total vs MPEG-1 | Median saving | Smaller than MPEG-1 | Mean PSNR | Pilot encode CPU |
|---|---:|---:|---:|---:|---:|
| [Default](../../ugc/summary.csv) | 4.16% saved | 13.85% | 133/183 | 39.03 dB | 1.00× |
| [One pass](summary.csv) | **8.58% saved** | 19.22% | 153/183 | 38.99 dB | **0.64×** |
| [Extended two-pass search](reference/summary.csv) | 16.56% saved | 25.38% | 172/183 | 39.35 dB | 1.91× |

The byte comparisons use the full review, while CPU ratios use the 24-clip pilot. All encoders used q26 with the same 30-frame group limit and complete short tails. Each row estimates MPEG-1 bytes separately at that encoder’s measured YUV PSNR using the [frozen matching protocol](../../ugc/protocol.md). All 183 windows had measured brackets. The difference between rows is sensitive to the change in the target PSNR.

| Matched savings against MPEG-1 | Default | One pass | Extended |
|---|---:|---:|---:|
| Outside pilot, 159 windows | 5.16% | 9.16% | 17.27% |
| 720 lines | 1.05% | 6.18% | 14.09% |
| 1080 lines | 5.86% | 9.92% | 17.92% |
| Gaming | 3.12% | 5.30% | 14.50% |
| Animation | 9.28% | 11.47% | 18.48% |
| Least temporal change | 23.62% | 25.67% | 30.44% |
| Most temporal change | −6.08% | 1.76% | 10.04% |

**Keep this build experimental.** Of 33 gaming windows, 32 got smaller than the default, but only eight maintained or increased PSNR. Mean gaming PSNR fell by 0.28 dB. Across all categories, 38 windows lost more than 0.5 dB and the largest drop was 1.45 dB. The extended search improved PSNR and size together on 175 windows at much higher encoding cost. The next useful comparison is how much of its reference-frame quality can be preserved in one pass.

The [per-clip results](scores.csv) and [measured points](points.json) use one 2–4 second excerpt per video from the [audited YouTube-UGC set](../../ugc/README.md). These are previously compressed opaque sources at 30 fps. They do not establish perceived quality, native 60 fps behavior or compression of game overlays. Thirteen one-pass windows reached the 40% savings target.

## Why these choices

The [pilot measurements](../../ugc/pilot.csv) cover the first 30 frames of each of 24 review windows. For each category and height, the ID with the smallest SHA-256 of its UTF-8 text was selected before comparing variants. The 24 windows were used to design the encoder. All reported full-window comparisons include them. The other 159 windows were outside this pilot. The 55 reserved sources stayed out of codec tests.

| Pilot variant | Bytes saved at q26 | Mean ΔPSNR | Estimated bytes saved at matched PSNR | Encoding CPU relative to default |
|---|---:|---:|---:|---:|
| Default two-pass | 0% | 0 dB | 0% | 1.00× |
| Default with SIMD pixel differences | 0% | 0 dB | 0% | 0.73× |
| SIMD without temporal weighting | 0.07% | −0.14 dB | −1.13% | 0.72× |
| One pass, scalar quantization | −7.03% | −0.08 dB | −8.31% | 0.33× |
| Scalar with revised motion search | −2.28% | +0.04 dB | −2.02% | 0.39× |
| Revised search with greedy coefficient decisions | 8.63% | −0.44 dB | 0.57% | 0.40× |
| Revised search with online trellis | 3.06% | −0.10 dB | 2.35% | 0.46× |
| Joint selection with all 256 tables | 6.10% | +0.05 dB | 8.59% | 0.71× |
| Joint selection with 32 tables and lower rate penalty | −0.40% | +0.37 dB | 7.84% | 0.70× |
| **One-pass rebuild** | **6.05%** | **+0.05 dB** | **8.54%** | **0.64×** |
| Extended two-pass reference | 7.56% | +0.39 dB | 15.11% | 1.91× |

These rows are alternatives. Several choices change together. The matched column uses each variant’s q26 YUV PSNR as the target and interpolates the default encoder’s log bytes between adjacent measured quantizers. All 24 targets were bracketed for each variant. When multiple brackets exist, the smallest estimate wins, with an exact q26 match taking precedence. Additional baseline quantizers brought the extended pilot estimate from 15.19% to 15.11%. Positive percentages mean smaller files. Matched savings use sums of bytes, giving larger clips more influence. At matched PSNR the rebuild won 15 of 24 cases. At q26 it made 13 smaller with equal or higher PSNR. Mean quality hides changes ranging from −0.89 to +1.82 dB.

The 32-table restriction cost about 0.05 percentage points of matched savings against full table selection. All 24 decoded YUV and luma squared errors were identical between those two variants. This comparison isolates the table restriction. The greedy variant used a 0.115 rate multiplier and no final comparison across predictions. Joint selection used 0.10 for coefficients and 0.13 for motion. The lower-penalty trial changed 0.10 to 0.08. The online trellis collected prices from preceding coded pictures after the first two pictures. The SIMD control produced the same sizes and distortion as the default encoder.

The pilot CPU ratios measure one encode per clip with a single Go scheduler thread on a Ryzen 7 5700U. A second [CLI check](cli.csv) alternated the order of the two builds across the same inputs, including startup and file I/O. Summed process CPU time was 163.50 s for the default and 92.46 s for the rebuild, a 43.4% reduction. This check measured 720 frames. The rebuild delivered 19,822,542 bytes against 21,098,988. The original decoder reproduced the recorded squared errors with both worker counts.

The original [measurement command](../../cmd/measure/main.go) replayed each file five times after validation. Averaging per-clip medians, single-worker decode CPU time went from 4.62 to 4.78 ms/frame. Four-worker CPU time summed across threads went from 6.58 to 6.73 ms/frame. These measurements ran alongside other encodes, so small timing differences may reflect machine load. They do not measure presentation latency. Decoder source and the 112-decision count are unchanged. Different symbol sequences can still change playback cost.

As a separate regression check, the 23 bundled 320×180 AOM excerpts at the 30-frame group limit went from 2,507,020 bytes and 35.12 dB to 2,364,138 bytes and 34.83 dB. Their average quality fell, so these sizes alone do not establish better compression at matched quality.
