# Game playback at group boundaries

Use `pata.NewBufferedPlayer(clip, 2)` during loading. Start the video and audio clocks when the first `Poll` delivers a frame. The player releases the first slot when the decoder delivers the second picture, or at end of clip for a single picture. Two back-to-back polls can still return a frame followed by an empty result. The slots persist across group boundaries. `pata.NewPlayer` delivers the first picture earlier and uses no extra pixel storage.

The buffered Go player queues read-only YUV views into five padded decoder pictures. Alpha still needs a copy per slot. The [handoff comparison](ownership/README.md) explains storage and lifetime. The [current 1080p60 benchmark](../../overview/README.md) measures all three worker counts with direct handoff. All earlier one-, two- and four-slot comparison runs below used copied slots.

The [per-frame timing comparison](cadence/README.md) records p99, p99.9 and worst time between new frames for direct playback and two or four buffered frames. It includes empty polls in each gap and reports startup separately.

The [1080p60 deadline study](deadlines/README.md) checks when the decoder provides a frame and how much time remains before the next refresh after copying the planes and simulating game work. It keeps the two-frame API.

The [earlier paired test](handoff/README.md) measures the earlier handoff, faster keyframe initialization and single-processor scheduling. The original comparisons below predate these changes.

The [direct YUV handoff study](ownership/README.md) tests a five-picture decoder pool, reconstruction shortcuts and alternatives to the four-picture schedule. The accepted handoff keeps the existing two-slot player API.

## Original 1080p results

All rows use the 1080p half of the [48-video timing set](../pacing/README.md). The same 24 videos contain 1,301 frames in 51 groups. Each player delivered 2,602 frames per row over two passes. The game loop spent 4 ms per tick in a busy loop before sleeping until the next tick. Each cell compares direct → buffered.

| CPU limit and rate | Repeated ticks | Repeats on first two frames of a group | Wakes ≥1 tick late | Median start ms | Worst start ms | Process CPU ms/frame |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 core, 30 fps | 5 → 0 | 4 → 0 | 0 → 0 | 10.86 → 28.96 | 32.59 → 75.44 | 7.64 → 7.99 |
| 1 core, 60 fps | 45 → 0 | 26 → 0 | 3 → 1 | 10.82 → 29.71 | 36.05 → 74.65 | 7.71 → 8.01 |
| 2 cores, 60 fps | 12 → 0 | 10 → 0 | 0 → 0 | 6.55 → 16.58 | 18.01 → 41.96 | 8.19 → 8.42 |

These runs favor two workers for 1080p60. On one core the game sometimes woke late even when a frame was ready. A separate [buffer depth comparison](depth.csv) at 1080p60 saw six repeats with one copied frame and one with two on a single core. Both depths had zero repeats on two cores. We kept two slots for headroom on one core. Timing varies between runs.

In the 720p half of the same set, 24 videos contributed 1,351 frames per pass. At 60 fps with two cores and the same 4 ms loop, repeats fell from five to zero and median startup increased from 3.65 to 8.76 ms. The [trial records](trials.csv) also include a single-core 60 fps run at both resolutions with no simulated game work.

## What takes time at a group start?

A full group starts in coding order 0, 4, 2, 1, 3. Frame 0 can appear immediately after decoding the keyframe. Frame 1 needs three more pictures. The [probe](_probe/start_test.go) measured those stages separately on one core, stopping after the work needed for the first two frames of each group. The warm figures use three replays after excluding the initial pass. The [raw measurements](phases.csv) include the first pass.

| 1080p stage | Observations | Mean ms | p95 ms | Worst ms |
| --- | ---: | ---: | ---: | ---: |
| Open group, prepare buffers and plan | 153 | 0.008 | 0.008 | 0.033 |
| Decode keyframe | 153 | 9.86 | 19.13 | 33.39 |
| Decode remaining pictures for frame 1 | 150 | 10.55 | 33.04 | 38.30 |

One group has only a single frame. Cold opening and planning averaged 0.086 ms across the 24 fresh processes. First touches of pixel memory count toward picture decoding. The probe excludes player copies and presentation.

## How to read the results

The [game timer](../../cmd/poll/main.go) runs a new process per resident clip. Direct and buffered builds ran concurrently on disjoint physical cores, reversing clip order and exchanging cores on pass two. CPU affinity and GOMAXPROCS match the requested worker count and include the game goroutine. Other pairs also ran on separate cores. The machine was a Ryzen 7 5700U running Linux amd64 and Go 1.27.4. This limits available cores while retaining the CPU's per-core speed. It does not emulate a specific handheld.

Startup includes player creation and polling at 100 μs sleep intervals. A repeat means an empty Poll after presentation started. The game holds its last texture and retries next tick, so video can fall behind audio. No frames are skipped. A late wake counts even if Poll succeeded. The union counts a tick with either issue only once. CPU includes the busy loop and polling. Peak RSS includes the compressed clip. Disk I/O, color conversion, texture upload and rendering are excluded. The [decoded checksums](../pacing/trials.csv.gz) matched for both players at one and two workers across all 2,652 source frames. Timing inputs were opaque.

## Reproduction

Use the [encoding study](../encoding/README.md) windows, frame counts and compressed SHA-256 values. From the repository root on Linux, summarize the checked-in results or time a prepared clip. The four numeric arguments specify workers, fps, simulated work in ms and frame count. Use fps zero for a separate decoded SHA-256 check.

```sh
python3 bench/hd/startup/report.py
export GOEXPERIMENT=simd CGO_ENABLED=0
mkdir -p bench/runs
go build -o bench/runs/poll ./bench/cmd/poll
taskset -c 0,2 bench/runs/poll direct 2 60 4 30 Gaming_1080P-66d2.pata
taskset -c 0,2 bench/runs/poll buffered 2 60 4 30 Gaming_1080P-66d2.pata
```

Each timing line corresponds to the final nine fields in trials.csv. The depth comparison is historical. To run the stage probe, use a temporary Go overlay to add the instrumentation test.

```sh
python3 - <<'PY'
import json
overlay = {"Replace": {}}
overlay["Replace"]["start_test.go"] = "bench/hd/startup/_probe/start_test.go"
json.dump(overlay, open("bench/runs/probe.json", "w"))
PY
go test -c -overlay=bench/runs/probe.json -o bench/runs/probe .
GOMAXPROCS=1 PATA_PACKET=Gaming_1080P-66d2.pata taskset -c 0 bench/runs/probe -test.run '^TestGroupStart$'
```
