# Wider motion search and table-aware costs across 183 videos

Historical measurements. See the [current encoder review](../../../hd/review/README.md).

**Keep both changes in the experimental HD encoder.** Savings against MPEG-1 at matched YUV PSNR rose from 15.27% to **17.18%** on 16,214 frames. Of the 135 videos outside the pilot, 134 improved. The two-candidate control remains available. The default Go module, decoder, bitstream and user settings are unchanged.

| Review group | Videos | Two rechecks | Combined | Gain in points | Improved | Beat MPEG-1 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| All | 183 | 15.27% | 17.18% | +1.90 | 182 | 174 |
| Pilot | 48 | 15.47% | 17.73% | +2.26 | 48 | 45 |
| Outside pilot | 135 | 15.22% | 17.03% | +1.81 | 134 | 129 |
| 720 lines | 99 | 13.21% | 15.27% | +2.06 | 98 | 92 |
| 1080 lines | 84 | 16.42% | 18.25% | +1.82 | 84 | 82 |
| Gaming | 33 | 12.06% | 13.82% | +1.76 | 33 | 31 |
| Sports | 11 | 9.36% | 11.01% | +1.65 | 11 | 8 |
| Least motion | 45 | 31.18% | 32.10% | +0.93 | 45 | 45 |
| Most motion | 46 | 9.08% | 11.25% | +2.18 | 46 | 39 |

Each savings column compares total Pata bytes with total estimated MPEG-1 bytes at that build’s measured quality. Improved counts videos where the combined build increased this saving. The last column counts combined outputs smaller than MPEG-1. Groups overlap.

- At q26 the files went from 418,917,368 to 408,069,132 bytes, down **2.59%**. 178 files shrank. Mean YUV PSNR went from 39.141 to 39.137 dB. The mean luma change was −0.004 dB.
- The median saving was 28.18%. 128 clips reached 20%, 107 reached 25% and 83 reached 30%. The total is 2.82 points below the current 20% target. Large files carry more weight in the total.
- The combined build used about **9.0% more encoder CPU**. The [pilot](../README.md) estimated 7.3% on first groups alone. Both runs use the same 80-decision player.
- Removing one creator at a time across 170 creators left gains of 1.88 to 1.97 percentage points. Gains use the totals before rounding the displayed percentages.
- The 46 highest-motion clips account for 49.3% of the combined Pata bytes. They improved on every clip, yet only 16 reached the 20% target. This group explains much of the gap between median and overall savings.

## Reaching 20%

At the same quality, 80% of the estimated MPEG-1 total is 394.17 MB. Pata needs to save another **13.90 MB** (3.41% of its current size). The 720-line group accounts for 8.34 MB of that gap and the 1080-line group for 5.55 MB. If all savings came from the highest-motion quarter alone, it would need to shrink by 6.90%. These are sizing calculations at fixed quality. A different quality requires a fresh MPEG-1 match.

See the [ten independent experiments](../../ideas/README.md) on the pilot subset. The [summary](summary.csv) retains the earlier thresholds. Columns ending in `saved20` count clips reaching 20%, and `gap20_bytes` gives the signed difference between Pata bytes and 80% of matched MPEG-1 bytes. Negative values indicate that a group already beats the target.

## Quality checks

Only one video lost matched savings. TelevisionClip_720P-7c06 grew by 4,624 bytes with a 0.004 dB PSNR drop. Both estimates use MPEG-1 without B-frames between q6 and q7. Its saving fell from 34.78% to 33.40%. The inspected crop shows very similar fabric folds and wall texture in both outputs.

The largest quality loss came on Vlog_1080P-21f5. The file shrank 13.61% while YUV PSNR fell 0.361 dB. The source has fine horizontal stripes during a fast pan. The combined output smooths more of those lines away, an effect also visible on Vlog_1080P-52fe from a different creator. In the [separate pilot measurements](../scores.csv), wider search alone raised PSNR on Vlog_1080P-21f5 by 0.020 dB. Table-aware pricing alone lowered it by 0.380 dB. The latter deserves the first look if we revisit texture retention. Neither source was removed or given special treatment.

We inspected the five largest whole-window PSNR drops, two further pilot cases and the matched regression. We re-encoded the raw windows with the command-line tools and decoded both versions with the previous four-worker HD player. Bytes, YUV error and luma error matched the benchmark. For each window we selected the frame with the largest drop in luma PSNR, then compared a 320×192 crop around the 64×64 area with the largest increase in squared luma error. Coordinates are the crop’s upper left. Frame numbers start at zero within each excerpt. Luma SSIM uses FFmpeg’s `ssim` filter across the entire window.

| Video | Frame | Crop x, y | Frame ΔY PSNR (dB) | Control Y SSIM | Combined Y SSIM |
| --- | ---: | ---: | ---: | ---: | ---: |
| Vlog_1080P-21f5 | 17 | 384, 448 | −0.584 | 0.90820 | 0.89634 |
| Vlog_1080P-52fe | 95 | 0, 640 | −0.275 | 0.93496 | 0.93136 |
| Vlog_1080P-45c9 | 58 | 1344, 320 | −0.262 | 0.95109 | 0.95018 |
| MusicVideo_1080P-34ff | 93 | 64, 832 | −0.186 | 0.92444 | 0.92197 |
| LyricVideo_720P-47a9 | 63 | 576, 384 | −0.278 | 0.97158 | 0.97103 |
| Animation_1080P-58d3 | 72 | 0, 640 | −0.315 | 0.97163 | 0.97126 |
| TelevisionClip_720P-31ce | 94 | 960, 0 | −0.353 | 0.97125 | 0.97141 |
| TelevisionClip_720P-7c06 | 10 | 768, 512 | −0.014 | 0.88314 | 0.88280 |

The other examples included blurred highlights, grass, fine grid patterns and a flat animated background. In the animation the maximum error increase fell on the background. A separate crop of the car showed similar wheel and body detail in both encodes. These targeted still-frame checks cannot establish how often artifacts occur during playback or replace a blinded viewing test.

## Method and limits

Both encoders ran again without trace counters on each of the [183 eligible review videos](../../../ugc/README.md). Every source file matched its pinned size, MD5 and SHA-256. For both runs the raw YUV hash, dimensions and frame count had to match the [full HD archive](../../hd/full/points.json). All 96 re-encodes from the [48-window pilot](../points.json) also matched the original byte counts, squared errors and luma squared errors exactly. Each group was decoded and scored against the input. The 55 reserved sources remained separate.

We used q26, fixed 30-frame restart boundaries and unpadded tails for both encoders. The [comparison](../../../ugc/protocol.md) holds the boundaries fixed for FFmpeg MPEG-1 too. We reused measurements from the full HD archive for identical inputs and measured 3 additional MPEG-1 points. Each Pata output requires an exact match or two adjacent quantizers bracketing its YUV PSNR in **both** MPEG-1 modes, with zero and two B-frames. We interpolate log bytes and use the smaller estimate. Each build therefore has its own MPEG-1 denominator. A change in the two savings percentages is an estimate at two nearby operating points. A direct comparison of Pata file sizes uses the actual outputs at q26.

Encoding CPU is summed process time on a Ryzen 7 5700U with one Go scheduler thread per encode. We interleaved both variants under concurrent load. Jobs resumed from completed measurements after interruptions. CPU ratios are approximate. The decode counters in the archive came from these same concurrent jobs and are unsuitable for drawing conclusions about playback latency.

These are 2–4 second excerpts of previously compressed 30 fps video. The additional 135 were outside the pilot and had been used in earlier codec reviews. The review covers a single quality setting and opaque video. It does not establish equivalent perceptual quality across game assets, other frame rates or alpha layers.
