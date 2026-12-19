# Buffered HD playback at 60 Hz

The comparison uses the same **24 opaque 1080p clips** throughout, with 1,301 pictures in 51 groups per pass. Twenty-two clips are 1920×1080 and two are 1440×1080. These are the 1080p half of the [timing set](../../pacing/README.md). The player holds two slots in every run.

## Paired comparison

Each row has four passes, 96 starts and 5,108 intervals after startup. The earlier and updated binaries played the same resident clip concurrently on separate physical cores. Every clip spent two passes on each CPU assignment with each build. The process had one Go processor per worker. Both builds used the same packets and matched the archived hashes of every clip's decoded planes.

| Workers and version | Start median ms | Gap p99 ms | Gap p99.9 ms | Worst gap ms | Tick p99 ms | Empty polls | CPU overruns | CPU ms/frame |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 previous | 31.83 | 20.16 | 30.23 | 36.12 | 14.27 | 4 | 24 | 8.42 |
| 1 updated | 29.76 | 19.11 | 23.64 | 34.03 | 7.64 | 4 | 2 | 8.52 |
| 2 previous | 20.17 | 17.75 | 18.24 | 20.75 | 9.43 | 0 | 0 | 8.81 |
| 2 updated | 18.63 | 17.76 | 18.95 | 24.71 | 9.51 | 0 | 0 | 8.87 |

On one core, gaps over 25 ms fell from 22 to 5. Both builds repeated a tick once per pass on `Gaming_1080P-66d2`. The updated decoder missed the first request for frame index 4 or 7 by 4.58–6.55 ms. The other two missed ticks were CPU overruns with the picture already ready. Per-clip median startup fell on all 24 clips.

On two cores, per-clip median startup fell on 20 clips. Tail latency remains a concern. Worst startup rose from 50.47 to 66.01 ms. The worst post-start gap was the second picture of `Animation_1080P-0c4f`. The game woke 7.60 ms late and spent another 0.45 ms polling and copying. The picture was already available. These tests cannot guarantee smooth 1080p60 on a target device.

To check startup separately, 16 fresh processes per clip stopped after the first successful poll. That gives 384 starts per configuration. On one core the median fell from 31.94 to 29.85 ms and p99 from 77.86 to 76.05 ms. On two cores the median fell from 19.25 to 17.12 ms and p99 from 46.68 to 44.90 ms. The 66 ms two-core start did not recur. Worst two-core startup was 48.03 versus 48.07 ms. These measurements exclude shutdown and are separate from the full plays.

Startup covers player creation through the first successful poll and CPU copy. The game checks every 100 µs during startup, subject to scheduler delays. The clock then advances at 60 Hz. Gaps measure time between completed successful polls, including any empty polls in between. The simulated game copies every visible YUV plane and runs a 4 ms busy loop after polling. The loop uses wall time and can be preempted. Tick time begins at the scheduled wake and ends after this work. It includes late wakeups. CPU per frame includes the game and all decoder work. Percentiles use pooled nearest ranks.

A CPU overrun means the work finished after the next scheduled tick. An empty poll repeats the texture and retries next tick. Both can occur on one tick. A gap over 16.67 ms alone does not establish that the display missed a refresh. Measurements exclude disk access, GPU upload, rendering and presentation. The Linux amd64 host used a Ryzen 7 5700U with Go 1.27.4. Restricting affinity does not reproduce every low-end device.

## What changed

* The HD decoder copies a shared 30 KiB row of neutral pixels to initialize keyframes. All decoder instances share that storage. Predicted frames keep the existing reference copy.
* Once the decoder has produced the second picture, the buffered player publishes the first slot and yields once before copying the second. Both slots remain owned by the player. Polling immediately again may find the second slot still in progress. Short clips flush as before.
* With one worker and one Go processor, the HD decoder gives waiting goroutines a chance to run after each band. This also affects direct synchronous decoding in that configuration. The library leaves the application's Go parallelism setting alone.

## Scheduling experiment

The initial six passes used the same clips, 144 starts and 7,662 intervals per configuration. A period of contention hit CPU 4 particularly hard. It accounted for 110 empty polls across the single-worker builds in pass three. The paired comparison above used different CPU sets and rechecked the final conditional yield. Keep the two runs separate.

| One worker | Median start ms | Gap p99 ms | Tick p99 ms | Empty polls | CPU overruns | CPU ms/frame |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Previous | 34.18 | 24.39 | 21.75 | 52 | 134 | 8.48 |
| Earlier handoff and neutral row | 28.96 | 30.90 | 26.54 | 111 | 247 | 8.49 |
| Also yield after every band | 31.34 | 20.11 | 9.76 | 29 | 5 | 8.60 |

The row copy and earlier handoff alone traded startup time for less preparation time before the next tick. Yielding between bands gave the game more chances to run. The [earlier two-worker experiment](../deadlines/README.md) found no benefit from yielding after every band with two workers. In this six-pass run the two-worker handoff reduced median startup from 27.36 to 24.57 ms. Gap p99 went from 18.42 to 18.50 ms. Neither two-worker build had an empty poll.

## Reproduction

Run the offline report from the project root. It validates each poll, coverage and the CPU rotation using the [recorded traces](trials). In the first experiment, `current` denotes the intermediate version without band yields and `yield` adds a yield after each band. The final comparison uses `previous` and `final`. The suffix gives the worker count.

```sh
d=bench/hd/startup/deadlines
python3 "$d/report.py" --handoff
```

The original variants have been retired. Use the [buffered playback benchmark](../../../overview/README.md#collect-new-frame-timings) for current measurements.
