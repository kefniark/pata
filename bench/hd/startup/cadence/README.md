# 1080p frame delivery after startup

**Two frames of lookahead were enough for two-core 60 fps playback on this machine.** Direct playback repeated 17 ticks across 3,831 gaps. Two and four slots both recorded zero repeats. The two-slot player cut the p99.9 gap from 34.18 to 18.02 ms. Only 0.44% of direct gaps exceeded 25 ms, so p99 alone missed the improvement.

These timings use the same 24 videos at 1080p as the [group startup study](../README.md), with 4 ms of simulated game work per tick. This is a new run with a per-tick trace. The earlier study recorded totals and maxima, so its results cannot give per-frame percentiles. Repeated ticks vary across runs, particularly on one core.

## Time between new frames

Start is the median time until the first frame. The three gap columns measure subsequent delivery, including repeats. All times are milliseconds. The ideal gap is 16.67 ms at 60 fps or 33.33 ms at 30 fps.

| Cores | fps | Slots | Start | Gap p99 | Gap p99.9 | Worst gap | Gaps over 1.5 ticks | Repeated ticks |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 2 | 60 | Direct | 7.30 | 17.66 | 34.18 | 34.32 | 17 | 17 |
| 2 | 60 | 2 | 17.16 | 17.67 | 18.02 | 25.83 | 1 | 0 |
| 2 | 60 | 4 | 24.76 | 17.64 | 18.73 | 20.12 | 0 | 0 |
| 1 | 60 | Direct | 10.83 | 33.45 | 52.47 | 67.18 | 91 | 103 |
| 1 | 60 | 2 | 28.98 | 21.43 | 32.11 | 40.26 | 24 | 10 |
| 1 | 60 | 4 | 38.83 | 20.31 | 32.22 | 40.32 | 12 | 4 |
| 1 | 30 | Direct | 11.02 | 35.14 | 63.38 | 68.54 | 3 | 3 |
| 1 | 30 | 2 | 28.56 | 35.79 | 36.98 | 37.21 | 0 | 0 |
| 1 | 30 | 4 | 39.55 | 34.91 | 37.28 | 38.56 | 0 | 0 |

The two-core 25.83 ms outlier happened on frame 2 of Gaming_1080P-66d2. The game woke 10.33 ms late after waking 1.18 ms late the previous tick. Poll returned a frame immediately. The four-slot worst gap also involved a late wake. The two maxima alone give weak evidence for a deeper queue. At one core and 60 fps, four slots helped the repeat count but still left 40 ms gaps. Use 30 fps when one core has to share the game loop.

## Game-thread time and memory

Poll cost measures the time spent inside the call. A cheap empty poll can still leave the same image on screen for another tick. The decoder runs in the background and does the same reconstruction work at every buffer depth.

| Cores | fps | Slots | Poll p99 µs | Worst Poll µs | Total CPU ms/frame | Extra YUV storage MiB |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 2 | 60 | Direct | 12.92 | 31.01 | 8.21 | 0 |
| 2 | 60 | 2 | 13.83 | 35.27 | 8.47 | 5.93 |
| 2 | 60 | 4 | 13.69 | 34.85 | 8.54 | 11.87 |
| 1 | 60 | Direct | 11.94 | 1,644.44 | 7.88 | 0 |
| 1 | 60 | 2 | 12.99 | 57.34 | 8.13 | 5.93 |
| 1 | 60 | 4 | 13.48 | 39.46 | 8.22 | 11.87 |
| 1 | 30 | Direct | 12.92 | 37.16 | 7.68 | 0 |
| 1 | 30 | 2 | 15.02 | 79.41 | 8.04 | 5.93 |
| 1 | 30 | 4 | 13.97 | 68.10 | 8.09 | 11.87 |

## How to read the measurements

The [game loop](../../../cmd/poll/main.go) starts its clock at the end of the first successful Poll. It spends 4 ms per tick in a busy loop, sleeps until the next scheduled tick, then polls once. If no picture is available, the game holds the last texture and retries on the next tick. No source frames are dropped. A gap spans two successive successful returns, including any intervening empty polls, scheduling delays and group boundaries. The first gap of each clip starts when frame zero becomes available to the game. Startup runs from player creation to that frame.

The 24 clips contain 1,301 source frames in 51 groups. Subtracting the first frame of each clip leaves 1,277 gaps per pass. At 60 Hz, three passes give 3,831 gaps per configuration. At 30 Hz, two passes give 2,554. Percentiles use nearest rank across the pooled gaps. A long gap exceeds 1.5 tick periods. A late wake starts at least a whole tick after its scheduled time. Poll time includes every post-start call, including unsuccessful polls. It measures time on the game thread with an empty upload callback. CPU includes the simulated game work. Pixel storage is calculated from visible opaque YUV420 planes, 3,110,400 bytes per slot. The recorded Linux process RSS had a common floor across many child processes, so it cannot reliably measure the extra storage here.

The direct mode borrows one picture from the decoder. Two and four refer to the number of copied frames ready before the player releases the first. Once playback starts, the producer can decode one additional picture while waiting for a free slot. The four-slot experiment changes only the player in a scratch build. Both modes copy each picture once and use identical compressed bytes. The production API remains unchanged. The second argument to `pata.NewBufferedPlayer(clip, 2)` selects workers.

All runs used the 1080p portion of the [same development windows](../../encoding/README.md). Each mode and worker count matched the archived compressed and decoded checksums before timing. Tests ran on a Ryzen 7 5700U, Linux amd64, Go 1.27.4, with GOMAXPROCS and physical core affinity set to the worker count. At 60 Hz all three players ran concurrently on separate cores, rotating assignments. Two single-core 30 Hz runs used their own cores. Each clip and configuration used a fresh process. Concurrent load, timer precision and Go scheduling affect the tails. The clock stops at the game callback. Disk I/O, texture uploads, rendering and display refresh are excluded.

## Reproduction

From the repository root, `python3 bench/hd/startup/cadence/report.py` validates and summarizes the [recorded trials](trials.csv.gz). Each tick records the requested zero-based frame index, success flag, wake delay, Poll duration and time since first delivery. All raw durations are nanoseconds. The timer writes the trace after playback.

The original variants have been retired. Use the [buffered playback benchmark](../../../overview/README.md#collect-new-frame-timings) for current measurements.
