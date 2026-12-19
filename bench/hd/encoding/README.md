# HD encoding speed · 48 videos · 2,652 frames

The optimized Go encoder took **14.4% less time on one worker**. With four workers it encoded a video **3.48× as fast** as the previous serial build, measured across all frames. Each configuration produced the same compressed bytes for every video. Every video finished faster in both optimized runs.

| Videos | Frames | Previous, ms/frame | One worker, ms/frame | Four workers, ms/frame | Four vs previous |
| --- | ---: | ---: | ---: | ---: | ---: |
| 24 at 720p | 1,351 | 189.48 | 162.20 | 57.25 | 3.31× |
| 24 at 1080p | 1,301 | 313.59 | 268.58 | 87.34 | 3.59× |
| All 48 | 2,652 | 250.37 | 214.39 | 72.01 | 3.48× |

| All 48 | CPU ms/frame across workers | Mean process peak RSS | Total Go allocations |
| --- | ---: | ---: | ---: |
| Previous | 250.22 | 331.5 MiB | 14.89 GB |
| One worker | 214.22 | 293.7 MiB | 10.59 GB |
| Four workers | 232.37 | 296.1 MiB | 10.72 GB |

Four workers spend 8.5% more CPU time than the optimized serial path. For a single asset the default favors shorter waits. When encoding many assets concurrently, one worker per process can save CPU. Set `GOMAXPROCS=1` for that mode. This setting affects the whole Go process.

## Implementation

- The [coefficient search](../../../rates.go) stores positions, counts and links in bytes. On amd64 the 65-entry table shrank from 3,120 to 780 bytes. Only the winning continuation needs a new context.
- The [forward transform](../../../rates.go) reuses SIMD loads across eight frequencies and preserves the order of additions. [Motion scoring](../../../search.go) accumulates the three predictions separately and sums the lanes covering the tile.
- [Row workers](../../../encoder.go) follow the previous row as soon as each top-right neighbor is available. Each writes its own events. Joining rows in order preserves the pricing decisions for the next band. The worker count is capped at four, the number of rows and GOMAXPROCS. Widths under 256 pixels stay serial.
- [Stream encoding](../../../encoder.go) reuses event and entropy buffers across groups. Each group starts with fresh prediction history and probability estimates.

## Measurement

These are exactly the [decoder timing](../pacing/README.md) development windows. Use 30 frames from the [pilot](../../ugc/pilot.csv) and the complete [review windows](../../ugc/windows.csv) for the IDs in [longmotion.csv](../rdc/longmotion.csv). Inputs were checked against the pilot and [review](../review/points.json) raw hashes. All measurements used opaque YUV420, quantizer 26 and the default 30-frame groups including short tails.

One run per video and configuration on a Ryzen 7 5700U, Linux amd64, Go 1.27.4 with standard library SIMD. Each fresh process encoded one memory-resident stream into a buffer. Input file I/O and output hashing were outside the timer. Up to eight single-worker processes or two four-worker processes ran concurrently on disjoint cores. The [trials](trials.csv) record CPU affinity. Hardware, shared load and clock speed can affect the results.

Elapsed time sums individual video times and divides by total frames. It measures time per video frame, so the speedup does not describe batch throughput. CPU sums process user and system time over all threads. RSS averages the per-video process high-water marks, including the resident input and output. Allocations count cumulative bytes allocated during encoding.

## Verification

From the repository root, verify frame coverage, output sizes and SHA-256 hashes against the archived [motion](../rdc/clips.csv) and [long motion](../rdc/longmotion.csv) packets, then print the tables.

```sh
python3 bench/hd/encoding/report.py
```

To time one prepared file on Linux, build the [timer](../../cmd/encode/main.go) and supply worker count, width, height and raw path. It prints wall ns, CPU ns, peak RSS in KiB, allocated bytes, encoded bytes and SHA-256.

```sh
export GOEXPERIMENT=simd CGO_ENABLED=0
mkdir -p bench/runs
go build -o bench/runs/encode-time ./bench/cmd/encode
bench/runs/encode-time 4 1280 720 input.yuv
```
