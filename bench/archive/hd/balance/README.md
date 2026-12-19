# Encoder-selected band boundaries

Historical measurements. See the [current encoder review](../../../hd/review/README.md).

**Keep this as a research build.** Changing the four horizontal bands reduced four-worker frame time by about 8.5% in two different sets of HD clips. Single-worker time was flat. Files grew slightly, every tested file needs a matching experimental player, and peak encoder memory increased. The [current HD encoder](../../../hd/README.md) and PATA v1 decoder are unchanged.

## Playback

| Sample | Workers | Fixed ms/frame | Balanced ms/frame | Time saved | Median saving | Faster clips | Fixed CPU ms/frame | Balanced CPU ms/frame |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Pilot | 1 | 3.6474 | 3.6478 | −0.01% | 0.14% | 15/24 | 3.643 | 3.642 |
| Pilot | 2 | 2.1000 | 2.0387 | 2.92% | 1.07% | 15/24 | 3.802 | 3.781 |
| Pilot | 4 | 1.4464 | 1.3224 | 8.57% | 4.26% | 16/24 | 4.389 | 4.328 |
| Additional videos | 4 | 1.2625 | 1.1562 | 8.42% | 4.84% | 19/24 | 3.742 | 3.670 |

The four-worker speedup over one worker rose from **2.52× to 2.76×** on the pilot. Gains at 720p were 15.44% and 11.56% across the two sets. At 1080p they were 4.44% and 6.35%. The two additional gaming clips saved 4.29% at 1080p and 10.87% at 720p. The pilot gaming clips saved 4.85% at 1080p and lost 1.78% at 720p.

The largest absolute gain in each set came from a vlog. Removing that clip leaves gains of 5.41% and 6.63%. The worst four-worker regressions were 8.10% on LyricVideo_720P-1c89 and 6.98% on MusicVideo_1080P-16e6. Four-worker decoder memory averaged 9.03 to 9.00 MiB on the pilot and 9.18 to 9.15 MiB on the additional set. Differences this small are within sampling variability.

## Compression and quality

| Sample | PATA v1 bytes | Experimental bytes | Growth | Fixed saving vs MPEG-1 | Balanced saving vs MPEG-1 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Pilot | 17,487,232 | 17,522,930 | 0.204% | 12.738% | 12.560% |
| Additional videos | 34,924,192 | 35,009,036 | 0.243% | 22.705% | 22.517% |

All 48 files grew. Only 412 of the 120,542 extra bytes are boundary markers. The remaining change comes from encoding the same decisions with new neighbors and entropy contexts. Decoded YUV matched by SHA-256 with one and four workers across all 2,652 frames. PSNR is unchanged. The 20.60% saving in the [183-video review](../../ideas/scale/refine/README.md) applies to PATA v1. The experiment has yet to establish that it clears 20% across that set.

The pilot took 211.97 CPU seconds to encode with fixed bands and 210.80 with balanced bands. Treat this sub-percent difference as inconclusive. Mean peak RSS rose from 166.59 to 172.86 MiB and the largest observation rose from 323.50 to 380.88 MiB.

## Decision

The gain is repeatable, but modest for the cost of a format change. Revisit it when changing the format for other reasons. Before promotion, limit encoder memory and verify compression on the full review. The prediction model also makes mistakes. The pilot simulation saved 9.28% of the slowest-band time with event counts and 10.05% with measured row costs. Applying the measured improvement only where the model predicted more than one average row of savings would retain 7.25% overall while reducing slower clips from eight to three. That last figure is a retrospective estimate.

## What changed

The experiment preserves motion search, quantization and all reconstructed reference pictures. The encoder keeps its normal equal-height search, saves the chosen motion and quantized coefficients and counts work per 16-pixel row. Every tile costs one unit, with five more for motion or coded content, four per coded block and one per nonzero coefficient recorded in the block context. These are heuristic weights. The encoder rounds each cumulative quarter of that work to a tile row, leaves at least one row for each band and re-emits prediction deltas and entropy contexts under the new boundaries. There is no second motion search.

The group carries one unsigned byte per band after the table selectors, four bytes for HD. It gives the exclusive ending row in units of 16 pixels. The decoder checks increasing ends, the height limit and exact coverage before starting any worker. Different predictor context resets also change the payload size. The experimental signature is `PATA\x04\x00`. Only the matching experimental decoder can open these packets.

The [complexity tool](../../../cmd/complexity/main.go) counts **89 decisions** in the same seven files. The [counts](complexity.csv) show 5,809 function body tokens, up 42, and three more validation calls. The decoder stores five row offsets. It still uses four independent readers and the same worker pool. The encoder retains more data until it can redistribute tiles.

## How the measurements work

- The [pilot](../../../ugc/pilot.csv) uses 24 existing clips, 12 at each resolution, with 30 consecutive frames each. Original files and raw windows matched the archived hashes. Its 720 frames supplied the row-level simulation and first comparison.
- The second comparison uses 24 other review clips and 1,932 frames. For each category and resolution, we excluded pilot creators and selected the smallest SHA-256 of `pata-bands/` followed by the source ID. The four-worker rule and weights stayed fixed. The [source manifest](../../../ugc/manifest.csv) and [windows](../../../ugc/windows.csv) define the input and frame range. All raw hashes and original Pata sizes and squared errors were checked against the [archived measurements](../../ideas/scale/refine/points.json). The reserved 55 clips were untouched.
- On the second sample a diagnostic encoder wrote both the original packet before repacking and the balanced packet after it. The regular players timed the two files separately. Encoder cost was measured with separate builds on the pilot only.
- [File results](clips.csv) list end rows in order, with a slash separating groups. YUV SHA-256 covers all visible planes in display order. The MPEG-1 reference uses the same matched-PSNR estimates as the [short comparison](../../../overview/files.csv) and [longer review](../../ideas/scale/refine/scores.csv). Compare total bytes within each sample. The samples differ in both sources and duration.
- [Playback trials](trials.csv) used the existing [measurement command](../../../cmd/measure/main.go), Ryzen 7 5700U, Linux amd64, Go 1.27.4, standard-library SIMD and CGO disabled. The pair ran concurrently on separate physical cores with CPU sets swapped and clip order reversed in trial two. The controls used the same number of workers. Timing covers resident YUV playback. There was no RGBA conversion, rendering or disk I/O during timing. Each trial uses medians of five warm replays after checking frame count and YUV squared error. Means weight clips and trials equally. Percent savings compare the means. Median savings use each clip’s own percentage.
- [Encoder costs](encoder.csv) use GNU time for two separate runs per build and clip. Up to four pairs ran concurrently on distinct cores, swapping cores in trial two. CPU includes user and kernel time. RSS is peak resident process memory in KiB. Encoding is offline. The opaque pilot does not measure alpha or renderer cost.

## Initial simulation

[Simulated results](simulation.csv) estimate milliseconds spent on the slowest band per frame, excluding worker dispatch and synchronization. For each pilot row the temporary instrumented decoder took the median of five warm single-worker timings. Each split sums row durations per band and takes the maximum per frame before averaging. The estimates assume a boundary change leaves row costs fixed.

- `equal` uses the existing cuts. `bytes` uses row bytes consumed plus one per tile. `events` uses the encoder work estimate. `timed` uses actual row durations.
- `texture`, `change`, `both`, `area` and `detail` are exploratory luma estimates sampled on a four-pixel grid. They use a spatial gradient, temporal difference, a mixture, a tightly clipped temporal difference and a texture-weighted temporal difference, respectively.
- `ideal` locally adjusts group cuts using recorded timings. It is a heuristic. `frame` moves boundaries every frame using measured time. Neither is an encoder result.
- `estimated_row_saving` in the pilot file results divides the estimated reduction in the sum of each frame’s largest band cost by the estimated work of one average row over the group. The optional one-row filter uses recorded pilot results for selected groups and assumes identical playback to the control elsewhere. No separate player was timed with that filter.
