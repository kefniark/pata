# Pata decoder timing · 48 videos · 2,652 source frames

The [codec comparison](../../overview/README.md) covers 24 short excerpts with 720 frames in all. This study includes those excerpts plus 24 different videos with 1,932 frames. Compare builds within this study. The [dataset guide](../../README.md#which-videos-do-these-numbers-cover) lists source frames separately from repeat timings.

## Short magnitude reader

The [new reader](../../../entropy.go) returns magnitudes 1 and 2 immediately after the first two binary decisions. They have no raw suffix bits. Larger values continue at prefix length two. Sharing the dimension validator removes the duplicated width and height range checks. The decoder still has 89 decisions. Encoded files, frame ordering, number of buffers and decoded pixels are unchanged.

### Paired result over 48 clips

Each build decoded the same source frames 12 times. The columns below pool both CPU assignments in [the experiment table](experiments.csv). Each cell shows previous → new. Times are milliseconds. The per-resolution sample counts are 16,212 at 720p and 15,612 at 1080p per build and worker count.

| Resolution | Workers | CPU per frame | p95 | p99 | Worst | Over 10 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 720p | 1 | 2.147 → 2.104 | 7.792 → 7.565 | 12.197 → 11.818 | 29.595 → 29.038 | 401 → 388 |
| 1080p | 1 | 3.594 → 3.535 | 12.095 → 11.805 | 21.672 → 21.479 | 37.664 → 36.358 | 1201 → 1166 |
| 720p | 4 | 2.477 → 2.434 | 3.349 → 3.313 | 5.410 → 5.443 | 12.980 → 12.406 | 32 → 33 |
| 1080p | 4 | 4.584 → 4.540 | 4.510 → 4.446 | 8.100 → 8.254 | 14.741 → 15.325 | 86 → 79 |

We kept the change for lower single-worker p99 and reduced CPU time across all four configurations. Four-worker p99 improved on the first CPU assignment and regressed on the second. Its pooled result was slightly worse at both resolutions. The four-worker 720p deadline remains a target with occasional misses. The [codec comparison](../../overview/README.md) uses the shorter 24-clip subset with a different timing protocol.

The screen used the three largest Pata files per frame in each resolution and clip-length class, 12 clips total. Seven variants tested smaller SIMD transform buffers (compact), partial vector motion stores (partial), delayed coefficient clearing (delayed), the short prefix (short), shared probability updates (unified), a density table (buckets) and fixed-point density multipliers (scaled). Only the short prefix lowered mean CPU by more than 1% at both resolutions. The next pass (prefix) ran on all 48 clips. Replacing the two motion copy sizes with a variable-length copy (straight) lost the gain. We kept the fixed copies.

For the final test, current denotes the previous reader and fast denotes the new one. Each pair ran concurrently, one process per build. Single-worker jobs used CPUs 0 and 2. Four-worker jobs used 0,2,4,6 and 8,10,12,14. The two rounds in each assignment reversed clip and worker order. A second assignment exchanged CPU sets for each clip. Each process used the same timer below, one hash pass and three warm replays. Both readers agreed on all 2,652 frames. To build the previous reader, apply previous-reader.patch from the repository root in a scratch checkout. The earlier schedule study below used that reader.

## Original schedule comparison

Four workers delivered **99.81%** of warm 720p callbacks within 10 ms. All 15 misses came on the second display frame of a group in Vlog_720P-2929. The worst took 12.22 ms. Use the [optional player](../../../player.go) to keep late frames off the game thread. These timings exclude rendering, disk I/O, color conversion and texture upload.

### Time until the next display frame

Each entry includes group starts and short tails. CPU is total process CPU per frame across workers. Other times are elapsed milliseconds. Every warm observation counts equally, including outliers.

| Size | Workers | Schedule | CPU | Mean | p50 | p95 | p99 | Worst | Over 10 ms | Over 16⅔ ms |
| --- | ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 720p | 1 | Previous | 2.044 | 2.041 | 0.202 | 11.402 | 25.656 | 29.090 | 529/8106 | 194 |
| 720p | 1 | Current | 2.056 | 2.053 | 0.638 | 7.708 | 11.889 | 29.433 | 195/8106 | 33 |
| 720p | 4 | Previous | 2.454 | 0.896 | 0.118 | 4.673 | 9.915 | 12.016 | 78/8106 | 0 |
| 720p | 4 | Current | 2.483 | 0.907 | 0.320 | 3.398 | 5.604 | 12.221 | 15/8106 | 0 |
| 1080p | 1 | Previous | 3.517 | 3.515 | 0.635 | 17.917 | 34.465 | 59.283 | 871/7806 | 422 |
| 1080p | 1 | Current | 3.573 | 3.571 | 1.766 | 12.129 | 21.968 | 39.477 | 613/7806 | 136 |
| 1080p | 4 | Previous | 4.547 | 1.520 | 0.438 | 6.744 | 11.588 | 21.875 | 186/7806 | 13 |
| 1080p | 4 | Current | 4.592 | 1.524 | 0.868 | 4.593 | 8.147 | 15.256 | 46/7806 | 0 |

The [decoder](../../../decoder.go) reconstructs pictures in reference order. A typical group starts with pictures 0, 4, 2, 1, 3. Previously it stopped whenever the next display picture was ready. Successive callbacks could require 1, 3, 0, 1, 0, 3, 0 pictures. It now returns frame zero immediately, decodes three pictures for frame one, then normally does one per callback until the last two are ready. This shifts work onto cheap callbacks, raising the median and lowering p95 and p99. Stopping playback early can leave up to two pictures already decoded ahead of display.

The first two frames of each group still matter. Across the other 7,482 warm 720p observations, four workers missed zero times and took at most 4.776 ms. One worker missed 87 times, all on the same vlog. Cold first-frame latency, measured separately over 48 starts per worker count, peaked at 6.732 ms with four workers and 20.637 ms with one.

- A [second paired test](two.csv.gz) tried decoding two pictures before each of the first two callbacks. Four-worker misses moved to the first frame. The count changed from 22 to 21, p99 rose from 5.332 to 5.968 ms and the worst cold start rose from 7.291 to 13.092 ms. We kept immediate first-frame delivery.
- [Running alone](isolated.csv.gz) with two workers gave 7.138 ms p99, 19.880 ms worst and 40/8106 misses. Four workers gave 5.221 ms p99, 11.527 ms worst and 8/8106 misses. All misses were in the first two frames of a group. The paired tests put more load on the machine.
- The schedule keeps four pictures, one optional alpha mask and [89 decoder decisions](../complexity.csv). Function bodies grew by 11 tokens to 5,778. The encoder and bitstream are unchanged. All 48 clips matched archived packet hashes and decoded pixel hashes agreed across schedules and workers. The [183-clip size result](../review/README.md) carries over. These 48 clips measure timing only.

## Polling from a game loop

The [game simulation](../../cmd/poll/main.go) started a resident clip, waited for the first frame, then polled once per scheduled tick until every frame had been consumed. An empty poll repeats the last texture and delays the next video frame. No frames were dropped. The test uses an empty upload callback. A late wake records when the game goroutine started more than 10 ms after the planned tick, even if a frame was ready.

| Tick interval | Workers | Frames | Repeats | Worst Poll ms | Worst startup ms | Late wakes | Worst wake delay ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 16⅔ ms | 1 | 1351 | 3 | 0.048 | 18.81 | 1 | 15.38 |
| 16⅔ ms | 4 | 1351 | 0 | 0.082 | 6.85 | 0 | 1.44 |
| 10 ms | 1 | 1351 | 11 | 0.028 | 17.93 | 3 | 13.25 |
| 10 ms | 4 | 1351 | 2 | 0.060 | 6.87 | 0 | 2.09 |

The [poll run](poll.csv) used each 720p clip once per configuration with the one-worker process pinned to CPU 8 and the four-worker process on 0,2,4,6 concurrently. Startup includes player creation and polling at 100 μs sleep intervals. Actual timer granularity and scheduling affect delivery. The player holds the input clip and one borrowed frame via a background goroutine and two channels. It adds 14 decisions in a separate package and no full-frame copy. A busy game, GPU work or audio synchronization can change these results. There is no hard deadline guarantee.

## Recheck the measurements

Linux amd64, Ryzen 7 5700U, Go 1.27.4, Go SIMD, no cgo. We used the [24 short motion encodes](../rdc/clips.csv) of 30 frames each and [24 longer encodes](../rdc/longmotion.csv) with their [review windows](../../ugc/windows.csv), all opaque. There are 1,351 distinct 720p frame positions and 1,301 at 1080p. Timing transparency needs a separate run.

The [paired runs](trials.csv.gz) used a fresh process per clip, trial, build and worker count. Each process hashed all visible planes in an untimed replay, then timed three warm replays. Trial two reversed order and swapped CPU sets. The paired sets were 0 and 8 for one worker, 0,2,4,6 and 8,10,12,14 for four. The isolated two-worker run used the first two CPUs of each set. GOMAXPROCS matched worker count. Each row stores the per-frame times in ns. Cold startup is repeated across the three rows for each process and counted once. Percentiles use nearest rank.

The [timer](../../cmd/decode/main.go) starts at DecodeGroup entry or the end of the previous callback, stops at callback entry, and charges group finalization to the final frame. File loading and group splitting are outside the timer. Run from the repository root with a matching HD clip and its frame count in CLIP and FRAMES.

```sh
python3 bench/hd/pacing/report.py
export GOEXPERIMENT=simd CGO_ENABLED=0
go run ./bench/cmd/decode 4 "$CLIP"
go run ./bench/cmd/poll direct 4 60 0 "$FRAMES" "$CLIP"
```
