# Direct YUV handoff, reconstruction and scheduling

Direct YUV handoff is now standard in Go for `pata.NewBufferedPlayer`. The two-slot API, packet format, encoder settings and presentation order stay the same. The comparison builder selects the original copying adapter for the baseline and uses the same current decoder core in both runs. Use `base` for the old copied player and `ring` for the accepted player. See the [overall benchmark](../../../overview/README.md) for the new four-worker results.

## Paired 1080p60 results

Both comparisons use **the same 24 opaque clips**, 1,301 source frames in 51 groups. They include 22 clips at 1920×1080 and two at 1440×1080. The two four-pass runs give 192 starts and 10,216 post-start frame intervals per row. Both binaries played the same clip concurrently on separate cores. Each clip spent four passes on each assignment. The Linux host used a Ryzen 7 5700U, Go 1.27.4 and one Go processor per worker. The [handoff study](../handoff/README.md) describes the 60 Hz clock, empty polls, CPU simulation and trace timestamps.

| Workers and version | Start p50 ms | Start p99 ms | Gap p99 ms | Gap p99.9 ms | Worst gap ms | Empty polls | Tick p99 ms | CPU ms/frame |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 copied | 29.43 | 75.83 | 18.80 | 25.93 | 33.68 | 8 | 7.06 | 8.41 |
| 1 direct YUV | 26.25 | 72.74 | 18.57 | 21.03 | 33.71 | 9 | 7.18 | 8.09 |
| 2 copied | 17.67 | 42.64 | 17.76 | 18.08 | 19.43 | 0 | 5.64 | 8.88 |
| 2 direct YUV | 15.91 | 41.19 | 17.73 | 18.10 | 18.20 | 0 | 5.72 | 8.66 |

Direct handoff reduced median startup and CPU in both paired runs. On one core the number of gaps over 25 ms fell from 13 to 9. The gaming clip `Gaming_1080P-66d2` still repeated a tick on every pass in both builds. One additional repeat on `MusicVideo_1080P-18f5` in the first direct run did not recur in the second. A single event gives little evidence of a systematic regression. Two cores had zero repeats and little change in gap percentiles. All four rows had zero CPU overruns. These measurements support direct handoff as a memory and startup improvement. The current schedule remains the default.

A game tick starts at the scheduled wake, copies the visible planes into a reusable CPU buffer on a successful poll, then runs a 4 ms busy loop. A late wake consumes budget. Gap percentiles pool intervals between successful polls and include holds. CPU per frame includes the game, copying and all decoder workers. Startup includes the first CPU copy but excludes loading the input. No GPU, display, audio or disk timing is included.

## How storage works

The previous buffered player copies visible YUV into two slots in addition to the decoder's four picture buffers. A naive handoff would let the decoder overwrite the first disposable picture while the game still uses it. HD keeps the four logical reference roles and rotates five physical pictures. It takes pictures in coding order and recycles them in display order. Before entering a callback, the decoder can have up to three pictures decoded but still awaiting delivery. Two more pictures protect the previous two callbacks. The player waits for the older slot to be released before returning from the callback. The queue order carries across group boundaries and a resize allocates a fresh pool. Alpha is still updated in place and copied separately.

The [lifetime test](../../../../player_test.go) compares output with a synchronous decoder and rechecks both previous YUV pictures on every callback. It exercises groups of lengths 1 through 31, trailing short groups, alpha changes, different dimensions and 1, 2 and 4 workers. A second check yields inside Poll. Separate hash passes verify the packet and decoded output for each timing clip. The player stops after a decode error. Direct handoff is for the two-slot player only. The one-slot and four-slot experiments use separate lifetime assumptions.

The [allocation probe](../../../cmd/memory/main.go) counted all Go bytes allocated between construction and shutdown, with resident input and no rendering. At both worker counts the median dropped from **17.97 to 14.99 MiB**. The 1920×1080 picture storage calculation uses 1920×1088 padded planes, 64 extra bytes per plane, and 3,110,400 bytes per visible copy. For a group with at least four pictures, this saves 3,087,168 bytes per full-sized player before allocator rounding. Five buffers are allocated even for one-picture clips, where direct handoff can cost more memory. These are allocation totals and buffer sizes. The process RSS high-water marks recorded by the launcher have a common floor and cannot resolve the difference.

The [complexity count](complexity.csv) covers the seven files used in that study. See the [current count](../../complexity.csv) for today’s decoder. It stays at 89 decisions but grows from 5,802 to 5,921 function-body tokens. Additional storage bookkeeping and a new constructor for the extended YUV lifetime are costs of direct handoff. Both counts exclude the optional player.

## Other experiments

Two preliminary one-worker comparisons ran more binaries at once and used fewer passes. Compare each with its own control. The input clips and 4 ms game simulation were the same. The [traces](trials) include every timed poll.

* **Reconstruction** — three passes per variant, 3,831 intervals. The control used 8.96 ms of CPU per frame and had seven empty polls. Using two taps for motion on just one axis (`axis`) used 8.89 ms and had eight empty polls. Bypassing rendering for stationary past-only tiles (`skip`) used 8.97 ms with nine empties. Always computing the four-tap average (`thin`) used 9.05 ms with six empties. None delivered a consistent improvement.
* **Scheduling** — in the same comparison, emitting as soon as each picture became available (`soon`) caused 49 empty polls. Moving the first forward reference into the keyframe callback on subsequent groups (`split`) had six empties and a worse worst gap. Waiting for the third callback before publishing either slot (`stage`) had six empties and raised median startup from 32.51 to 37.40 ms. The preliminary `ring` was an opaque-only feasibility check. The paired runs above used the tested implementation.
* **Four-picture cycles** — two passes, 2,554 intervals per variant. After emitting index i, the decoder normally targets min(count, i+4) coded pictures before the next callback. Each `phaseN` defers one decode when bit (i modulo 4) of N is set. Masks 2, 4, 8, 6, 12 and 14 caused 7, 11, 7, 10, 8 and 9 empty polls respectively. Advancing one decode at i modulo 4 equal to 1 caused nine. The control had four. Keep the existing schedule.

## Why the gaming clip still stalls

The [single-worker CPU profile](all.txt) covers two warm passes over all 24 clips. The [diagnostic profile](gaming.txt) repeats the one clip with consistent misses 32 times. Both use the current synchronous HD decoder, with no player copies, game or renderer. The percentages include callees. They describe whole clips and cannot isolate an individual frame.

| Work | All clips | Gaming_1080P-66d2 |
| --- | ---: | ---: |
| Reading and placing nonzero coefficients | 23.38% | 54.68% |
| Reconstructing 8×8 blocks (add8) | 19.57% | 14.52% |
| Motion prediction (tile.predict) | 35.23% | 20.90% |

The coefficient reader is the largest difference. Its work includes decoding zero runs, levels and signs, dequantizing and placing coefficients in zigzag order. A targeted experiment on dense coefficient blocks has more potential on this clip than further motion sampling shortcuts. Measure it on the full set as well. The [dense coefficient study](../../../archive/hd/dense/README.md) covers earlier attempts.

## Reproduction

The report validates the checked-in traces offline. It checks clip coverage, poll timestamps, retry deadlines, CPU rotation for the paired comparison, and allocation sample frame counts.

```sh
h=bench/hd/startup/ownership
python3 "$h/report.py"
```

The original copy-based player has been retired. Use the [buffered playback benchmark](../../../overview/README.md#collect-new-frame-timings) for timing and the following commands for allocations and CPU profiles on Linux.

```sh
export GOEXPERIMENT=simd CGO_ENABLED=0
out=$(mktemp -d)
go run ./bench/cmd/memory 2 bench/runs/packets/*.pata
go build -o "$out/profile" ./bench/cmd/profile
taskset -c 2 "$out/profile" "$out/gaming.prof" 32 bench/runs/packets/Gaming_1080P-66d2.pata
taskset -c 8 "$out/profile" "$out/all.prof" 2 bench/runs/packets/*.pata
go tool pprof -top -cum "$out/profile" "$out/all.prof"
go tool pprof -top -cum "$out/profile" "$out/gaming.prof"
```
