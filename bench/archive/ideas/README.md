# Ten ways to improve the HD encoder

Historical measurements. See the [current encoder review](../../hd/review/README.md).

The [original 183-video control](../anchor/full/README.md) saved **17.18%** against MPEG-1 at matched YUV PSNR. Reaching 20% requires 13.90 MB fewer bytes at the current quality. The trials below cover the same **48 pilot videos** as the [anchor study](../anchor/README.md), where that control saved **17.73%**. The remaining 135 review videos and the 55 reserved videos were outside this experiment.

The [combined test of 1, 2 and 4](combined/README.md) reached **19.83%** on these 48 videos. It also isolated a gaming quality regression from adaptive restarts.

The [full quality review](quality/README.md) compares #1 + #4 with adaptive restarts or separate motion candidates across all 183 windows. #1 + #3 + #4 reached **18.59%** and had the more stable quality of the two additions.

The [two-scale search](scale/README.md) reached 19.69%. [Independent reference searches and final refinement](scale/refine/README.md) reached **20.60%** on the same 183 review videos.

## Ranked by change in matched savings

| Experiment | vs MPEG-1 | Gain (pp) | Improved / 48 | Bytes | Δ PSNR (dB) | Encode CPU | Omit one (pp) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Wider search on intermediate frames | 18.92% | +1.194 | 40 | −1.29% | +0.0055 | +13.4% | +1.081 to +1.227 |
| Adaptive restarts | 18.41% | +0.680 | 29 | −1.52% | +0.0075 | −0.8% | +0.552 to +0.797 |
| Separate motion candidates | 18.32% | +0.587 | 43 | −0.44% | +0.0109 | +6.3% | +0.512 to +0.639 |
| Motion code costs | 17.95% | +0.219 | 40 | −0.49% | −0.0155 | +1.6% | +0.157 to +0.280 |
| Hadamard ranking | 17.90% | +0.174 | 37 | −0.04% | +0.0080 | +2.5% | +0.143 to +0.188 |
| Wider trellis | 17.88% | +0.147 | 38 | −0.25% | −0.0047 | +7.6% | +0.129 to +0.216 |
| Camera translation | 17.79% | +0.057 | 30 | −0.04% | +0.0016 | +1.0% | +0.047 to +0.066 |
| Pooled coefficient costs | 17.76% | +0.031 | 20 | +0.02% | +0.0058 | +1.2% | +0.013 to +0.046 |
| Color-aware ranking | 17.75% | +0.018 | 21 | +0.01% | +0.0021 | +4.9% | −0.003 to +0.050 |
| Projected motion hints | 17.71% | −0.024 | 28 | +0.03% | −0.0005 | −0.4% | −0.037 to +0.025 |

The last column gives the range of aggregate gains when removing each video in turn. Small CPU changes are within the noise of this concurrent run. Each change was measured on its own. Their gains can overlap.

## Recommendation

**Validate wider search on intermediate frames first.** It led both halves, gained 1.54 points in the highest-motion quarter and reduced actual bytes by 1.29% with a small mean PSNR increase. The largest clip PSNR loss was 0.007 dB. It cost 13.4% more encoder CPU. A useful next test would compare that search with a cheaper version triggered by poor matches in the initial search. No trial reached 20% on this pilot or changed the accepted encoder.

- **Consider separate motion candidates as a lower-cost alternative.** This method improved the most clips, 43 of 48. Both motion trials improved 38 of the same videos. Selecting whichever of the two produced higher matched savings on each video after seeing the results would give 18.973%, only 0.049 points beyond wider search. This illustrative selection cannot predict the result of combining the algorithms within a frame.
- **Keep adaptive restarts offline for now.** They saved the most actual bytes. They also caused the largest quality regression. Gaming_1080P-66d2 changed from groups of 30, 30 and 17 frames to 17, 30 and 30. Pata saved 89,082 bytes but lost 0.409 dB. Its matched saving dropped by 3.40 points. All five unchanged schedules reproduced the control exactly.
- **Test motion code costs as a complement.** Modeling the actual vector syntax helped 40 clips with a small CPU change. LyricVideo_1080P-5461 saved 26,776 bytes and lost 0.111 dB. Hadamard ranking is another possibility for quality. It helped all eight gaming and sports clips but only saved 0.043% of actual bytes overall.
- **Defer the other five.** The wider trellis gained just 0.016 points in high motion and cost 7.6% more CPU overall. The other four changed matched savings by less than 0.06 points each in either direction.

## Where the rankings change

Gains below are in percentage points against the same control within each selection. The two halves each contain one video per category and height. See the [per-video table](scores.csv) for the selected B-frame mode, quantizers, actual Pata bytes and matched MPEG-1 estimates.

| Experiment | First 24 | Second 24 | 720 lines | 1080 lines | Highest motion | Gaming and sports |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Control saving | 13.03% | 24.28% | 19.61% | 16.51% | 12.36% | 8.87% |
| Wider search on intermediate frames | +1.161 | +1.245 | +1.173 | +1.207 | +1.539 | +1.360 |
| Adaptive restarts | +0.557 | +0.873 | +1.164 | +0.360 | +0.452 | +0.319 |
| Separate motion candidates | +0.549 | +0.646 | +0.544 | +0.615 | +0.706 | +0.441 |
| Motion code costs | +0.176 | +0.277 | +0.153 | +0.260 | +0.191 | +0.181 |
| Hadamard ranking | +0.216 | +0.116 | +0.173 | +0.174 | +0.223 | +0.241 |
| Wider trellis | +0.083 | +0.231 | +0.252 | +0.081 | +0.016 | −0.066 |
| Camera translation | +0.037 | +0.084 | +0.053 | +0.059 | +0.046 | +0.086 |
| Pooled coefficient costs | +0.041 | +0.016 | +0.036 | +0.028 | +0.033 | +0.043 |
| Color-aware ranking | +0.009 | +0.030 | +0.023 | +0.014 | +0.027 | +0.015 |
| Projected motion hints | −0.064 | +0.032 | −0.005 | −0.037 | −0.057 | −0.119 |

## Implementations

Each experiment starts with the anchor control. All reuse the pure Go SIMD player and the same bitstream. The patches change only encoder code. The restart experiment changes where the offline benchmark splits raw input before calling the encoder. No new encoder options ship with Pata.

| Trial | What the encoder does |
| --- | --- |
| Wider search on intermediate frames | On expensive tiles between anchors, try a second motion search within ±32 pixels. Check the past, the future and their average on a sparse grid, refine to half a pixel and evaluate one more residual. |
| Separate motion candidates | Retain the best motion vector for each prediction direction during search. Give distinct finalists a full residual evaluation on expensive tiles. The bitstream still carries one vector. |
| Projected motion hints | Follow the anchor motion to the estimated location of an object in the intermediate frame. Use the nearest projected tile center as the start of the search. |
| Motion code costs | Learn the bit costs of wrapped signed motion deltas from the 28 existing axis contexts. Use the new estimates for final candidate selection. |
| Wider trellis | Retain eight recent predecessor choices plus the empty path when quantizing each coefficient. The control keeps three plus the empty path. |
| Pooled coefficient costs | Estimate initial symbol prices using all four density classes for the same plane type, frame role and frequency band. Reduce pooling as each context accumulates observations. |
| Hadamard ranking | Rank the two local motion refinements by the absolute transformed luma difference using 4×4 Hadamard transforms. |
| Color-aware ranking | Include both chroma planes when ranking local motion candidates. The control already scores all three planes in the final comparison. |
| Camera translation | Estimate a shared displacement from up to 60 sample tiles per forward anchor and offer it on expensive tiles when enough sample vectors agree. |
| Adaptive restarts | Use source texture and change to move restarts near scene cuts or inexpensive keyframes. This offline method needs the input length. It keeps the same number of groups and the 30-frame maximum. |

## Reading the results

The control is named `hd` here and `both` in the [previous pilot](../anchor/README.md). The matched saving is one minus the ratio of total Pata bytes to total estimated MPEG-1 bytes. Each variant gets its own estimate at its measured YUV PSNR. The gain is the difference between those savings in percentage points. File size compares actual bytes at q26. Quality change is the mean of the clip differences. Positive CPU changes mean slower encoding. Timing includes scheduling in the restart trial. Decode speed was outside this comparison.

We re-encoded and decoded all 48 windows for each of 11 builds, totaling 528 measurements. Each input matched the archived raw SHA-256, geometry and frame count. The control reproduced the archived byte count, squared error and luma squared error for every window. The Go fixture tests use digests checked with the existing four-worker HD player. Different encoders can legitimately choose different pixels.

The [matching protocol](../../ugc/protocol.md) requires adjacent quantizer measurements or an exact match for both MPEG-1 B-frame modes. The smaller interpolated estimate counts. The [original HD measurements](../hd/full/points.json), [earlier cost study](../budget/points.json) and [pilot](../anchor/points.json) supplied compatible points. We measured 5 additional points. MPEG-1 restarts with Pata for the adaptive trial, which moved boundaries in 43 windows. This makes the comparison sensitive to how both encoders respond to different restart locations.

We retained the [original pilot selection](../../hd/README.md#scope-and-protocol), two windows per category and height. First and second refer to SHA-256 order within each pair. The second 24 ran first in this experiment. Both halves have been used in development and evaluation. The 55 reserved videos remain separate. The high-motion group is the top quarter of the 48 by [source motion](../../ugc/audit.csv). Gaming and sports cover only four windows each. Leaving one video out tests dependence on one source. It does not measure uncertainty across all games.

CPU uses summed encoder process time with one scheduler thread per job on a Ryzen 7 5700U. Up to 16 encodes ran concurrently in shuffled blocks. The second 24 used separate concurrent queues for motion pricing, the two shortlist changes and the remaining variants. The first 24 used one interleaved queue for all variants. Contention makes small CPU differences unreliable.
