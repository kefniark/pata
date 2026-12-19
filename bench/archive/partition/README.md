# Does 16×16 motion prediction limit HD compression?

Historical measurements. See the [current encoder review](../../hd/review/README.md).

**Keep fixed motion for now.** Allowing 8×8 luma corrections improved matched savings on 41 of the 48 balanced windows. The gain was real but small, even in the categories where the fixed encoder struggled. The split decoder requires an incompatible packet format and raises the complexity score from 80 to 86.

| Windows | Count | Fixed saving vs MPEG-1 | Split saving vs MPEG-1 | Split byte reduction vs fixed | Mean PSNR change |
| --- | ---: | ---: | ---: | ---: | ---: |
| Balanced sample | 48 | 15.82% | 17.64% | 1.24% | +0.033 dB |
| 720 lines | 24 | 17.83% | 19.30% | 0.80% | +0.036 dB |
| 1080 lines | 24 | 14.52% | 16.56% | 1.51% | +0.030 dB |
| Highest motion quarter | 12 | 10.24% | 12.70% | 1.67% | +0.058 dB |
| All gaming | 33 | 12.28% | 14.41% | 1.21% | +0.048 dB |
| All sports | 11 | 9.74% | 10.75% | 0.38% | +0.041 dB |

The MPEG-1 columns use estimated bytes at each build's measured quality. The direct comparison uses actual Pata files at q26. The balanced set shrank from 89,451,818 to 88,342,650 bytes. Only 29 files shrank, and one gaming clip (Gaming_1080P-6e45) accounted for 588,462 of the 1,109,168 bytes saved. Removing any single source left the matched gain between 1.32 and 1.93 percentage points. Both builds beat MPEG-1 on 45 of 48 windows. The count saving at least 40% fell from eight to seven.

The original four gaming clips suggested a 4.66 percentage point gain. The other 29 gained 1.88 points. Across all gaming clips, 28 improved at matched PSNR and 30 beat MPEG-1 with either build. All 11 sports clips improved, but the same eight beat MPEG-1. Gaming_1080P-66d2 still took 24.44% more bytes than MPEG-1, down from 26.15% more.

The [full fixed-motion review](../hd/full/README.md) found no window in the highest motion quarter that reached 40% savings. Neither build reached that target on the 12 highest motion windows in this balanced comparison. Before spending more decoder complexity on smaller blocks, measure the bytes spent on motion, residual coefficients and keyframes on those windows. That breakdown can show how much a better predictor or a better coefficient model could save.

## What changed

The [HD encoder](../../hd/README.md) always starts with one 16×16 motion vector and direction shared by luma and chroma. It retains a 30-frame group limit, short tails, q26, the same reference schedule, 8×8 transforms and the same coefficient coding in both trials.

The experimental encoder can replace the prediction for any subset of the four 8×8 luma blocks in a tile that would otherwise send a residual. It tests other reference directions, stationary prediction and local motion refinements at four, two and one half-pixel units. It compares the new residual plus estimated motion cost with the original block and charges for signaling the split. It then recomputes coefficient contexts for the selected blocks. Chroma and the vector used to predict neighboring tiles stay on the base motion.

The format changes use a version 2 signature. Each active inter tile carries a split flag. Split tiles have four mask bits and each replacement carries two signed motion deltas plus an optional direction change on bidirectional frames. The player uses the same SIMD predictor with different bounds for 8×8 blocks. The decoder grows from 80 to 86 control-flow decisions and from 5,236 to 5,419 function-body tokens. All six additional decisions are in tile prediction. The worker pool, four frame buffers and lossless alpha are unchanged. Version 1 and version 2 reject each other's packets.

This tests a local correction to the winning tile prediction. It does not evaluate a general quadtree, separate chroma vectors, splitting skipped tiles or an exhaustive joint search over all four motion vectors. A small gain here cannot rule out those approaches.

## Scope and checks

The balanced set uses the [original 48 review windows](../hd/points.json), two per category at each of two heights. The follow-up includes all 33 gaming and 11 sports sources from the review split. Eight already belong to the balanced set, so 84 distinct windows were encoded with partitioning. The category extension was chosen after seeing early results. It is reported separately. No reserved clips were used.

Each comparison uses the [same source windows and MPEG-1 protocol](../../ugc/protocol.md) at each build's own measured YUV PSNR. All videos are previously compressed 30 fps material. The comparison measures one quality setting. PSNR alone does not establish perceptual equivalence.

The [archived measurements](points.json) retain source hashes, bytes, squared errors and MPEG-1 trials. [Scores](scores.csv) cover all 84 sources. The [summary](summary.csv) uses only the balanced 48. The [comparison table](comparison.csv) separates the balanced sample, full categories and additional category windows. Its motion quarters rank the balanced 48 by the pre-existing source audit. The interactive report uses the 183-video review ranks for its motion filters.

The tests include all 16 quadrant masks, all permitted reference directions, border taps checked against scalar arithmetic, reference reconstruction, every legal group length and lossless alpha. The separate offline regression on 23 bundled 320×180 clips used 2,290,148 bytes at 35.24 dB, compared with 2,356,174 bytes at 35.18 dB for fixed motion. Decoder throughput was not remeasured.
