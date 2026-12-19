# 1080p60 deadlines with two buffered frames

Keep `pata.NewBufferedPlayer(clip, 2)` and call `Poll` near the start of the game's render tick. The argument selects two decoder workers. The player always has two slots. Start the media clock with the first successful poll. Use the remaining tick for game and rendering work. Decode readiness, time between successful polls and completion of a refresh are three separate measurements.

The results below predate the [paired handoff study](../handoff/README.md). Its final comparison uses the same CPU copy and simulated game work on both one and two cores.

## Does the CPU finish before the next refresh?

Each row uses the same 24 clips and two passes. For each tick, the timer wakes, polls the buffered player, copies the visible Y, U and V planes into one reusable CPU buffer, then runs a busy loop for the specified time. The deadline is the **next scheduled tick** on a fixed 60 Hz clock. Elapsed time starts at the scheduled wake, so a late wake, the poll, the copy and preemption all consume the 16.67 ms budget. The busy loop uses elapsed time and can itself be preempted. Its duration is a workload model.

| Game work | Frame intervals | Poll and copy p99 | Elapsed p99 | Worst elapsed | Least time remaining | Empty polls | CPU overruns |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 4 ms | 2,554 | 0.62 ms | 5.83 ms | 10.66 ms | 6.01 ms | 0 | 0 |
| 8 ms | 2,554 | 0.60 ms | 9.58 ms | 11.94 ms | 4.73 ms | 0 | 0 |

Both tests used two workers on two physical cores. The time between successful polls still reached 18.74 and 18.05 ms respectively. Variable wake times can produce gaps over 16.67 ms even when each tick finishes on time. The games tested here are simulated. The copy destination adds 2.97 MiB of benchmark memory. A real engine still needs time for driver calls, GPU transfer, composition and presentation. No GPU or display measurements are included. Check those stages on the target device before claiming 1080p60 support.

## When does a frame become available?

The [timestamp patch](../../../overview/trace.patch) records the time just before the producer sends a finished frame into the queue. The trace is read after shutdown. For each picture, lead is the scheduled time of its first requested poll minus this timestamp. The timer retains that deadline if an empty poll forces a retry. A negative lead means the producer was late even if the game woke later and saw the frame ready. A positive lead does not guarantee the send completed before preemption. Empty polls are recorded independently.

The scheduler screen used two physical cores and 4 ms of simulated work per tick. It ran three passes per mode. Each mode had zero empty polls and zero late pictures across 3,831 intervals. The table compares the actual time between successful polls. CPU includes the game and all decoder workers. The decoder and public API are unchanged.

| Configuration | Gap p99 ms | Gap p99.9 ms | Worst gap ms | Minimum lead ms | CPU ms/frame |
| --- | ---: | ---: | ---: | ---: | ---: |
| Two workers, two Go processors | 17.65 | 17.81 | 18.13 | 16.67 | 8.53 |
| Yield after each decoded band | 17.63 | 18.03 | 18.69 | 16.69 | 8.79 |
| Two workers, three Go processors | 17.64 | 17.87 | 19.10 | 16.70 | 8.48 |
| One worker, two Go processors | 17.68 | 17.91 | 17.97 | 15.02 | 8.38 |

The yield experiment added CPU work without improving the tail. Increasing GOMAXPROCS to three still left the game and decoder sharing two physical cores. Neither change earned a place in the library. The first scheduling run was discarded because the experimental overlay pointed at the backing file instead of the virtual Go source path. The corrected binary was checked for a call to runtime.Gosched and both affected comparisons were rerun.

The reserve and load tests used two passes each. They compared two workers on two cores (shared), two on three cores (spare) and three on three cores (three). All six cases delivered every frame before the scheduled poll with 4 or 8 ms of simulated game work. Worst gaps ranged from 17.86 to 20.54 ms. A third core gave mixed results across percentiles. Keep the game's existing Go parallelism setting.

The siblings test places both hardware threads on the same physical core and allows two Go processors. With 4 ms of simulated game work, one decoder worker had an 18.06 ms worst gap and two workers had 20.47 ms. Both delivered every frame before its target. This setup differs from limiting the entire process to one logical CPU. The [one-CPU study](../cadence/README.md) recorded repeat ticks at 60 fps.

## Coverage and reproduction

All runs use the 1080p half of the [existing timing set](../cadence/README.md), with the same opaque Pata packets and the same 51 groups. There are 22 clips at 1920×1080 and two at 1440×1080, with 1,301 frames in all. Startup excludes the first picture from the interval totals, leaving 1,277 intervals per pass. Later group boundaries are included. Each process reads a resident clip, sets the Go parallelism limit independently of the requested worker count and polls on a fixed 60 Hz schedule. An empty poll holds the last texture and retries next tick. The frame hashes are checked separately from the timing runs.

The benchmark machine was a Ryzen 7 5700U running Linux amd64 and Go 1.27.4. Each comparison runs processes concurrently on distinct CPU sets. The CPU sets, worker counts, Go parallelism and per-tick data are in [trials](trials). Background load can vary between runs. CPU affinity limits available cores while retaining the per-core performance of this machine.

The [report](report.py) verifies coverage and timing consistency. Each tick stores the frame index, success flag, wake delay, poll duration, time of return, producer timestamp and, for the copy experiment, time after game work. Times are nanoseconds relative to the first displayed frame, except for durations. Repeated ticks count toward the next gap. The report shows pooled nearest-rank percentiles in milliseconds. `minLeft` is the smallest time remaining immediately after Poll. The copy summary also measures time remaining after game work. CPU includes the game loop.

Run the offline report from the repository root.

```sh
python3 bench/hd/startup/deadlines/report.py
```

The original variants have been retired. Use the [buffered playback benchmark](../../../overview/README.md#collect-new-frame-timings) for current measurements.
