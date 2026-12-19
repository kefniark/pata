# Pata encoder and decoder

The [183-video review](review/README.md) measured **20.43%** aggregate savings and
**29.77%** median savings over MPEG-1 at matched YUV PSNR.

The [encoder](../../encoder.go) combines [wide motion search, local refinement and
Hadamard scoring](../../search.go) with
[rate estimates](../../rates.go). All players read the same PATA v1 groups.

Run these commands from the repository root.

```sh
export GOEXPERIMENT=simd CGO_ENABLED=0
go build ./cmd/pata
go test ./...
go vet ./...
```

## Encoding speed

The encoder uses up to four workers automatically. Set `GOMAXPROCS=1` for serial encoding. On the [48-video timing set](encoding/README.md) covering 2,652 frames, encoding averaged 250.37 ms/frame before optimization, 214.39 ms/frame with one worker and 72.01 ms/frame with four. Both modes reproduced every archived stream byte for byte.

## Frame pacing

The [1080p60 comparison](startup/handoff/README.md) measures startup and the time between delivered frames with a simulated game and a full CPU copy of each picture. The Pata decoder initializes keyframes from one shared 30 KiB row. With one worker and one Go processor it also lets other goroutines run between bands. The two-slot player publishes its first frame as soon as the second is decoded.

The two-slot [buffered player](startup/README.md) now uses [direct YUV handoff](startup/ownership/README.md) in this build. On 24 opaque 1080p videos, two and four workers each completed 5,108 post-start intervals without a repeat or CPU overrun. The [overall benchmark](../overview/README.md) measures startup, presentation gaps and software decoding separately.

The [short magnitude reader](pacing/README.md#short-magnitude-reader) reduced single-worker p99 from 12.20 to 11.82 ms at 720p and 21.67 to 21.48 ms at 1080p. Four-worker p99 rose by 0.03 and 0.15 ms respectively. CPU fell in each configuration. That version had 89 decisions and 5,921 function body tokens. See the [cross-codec comparison](../overview/README.md) for per-resolution p99 and counts over 10 ms.

### Earlier scheduling change

On [24 clips at 720p](pacing/README.md), spreading reconstruction across display callbacks reduced four-worker p99 from 9.915 to 5.604 ms. Calls over 10 ms fell from 78 to 15 out of 8,106. All remaining misses came from a single clip at group startup. The schedule adds 11 function body tokens for a total of 5,778 and keeps 89 decoder decisions. The optional [game player](../../player.go) lets the game thread poll for frames.

## Single-worker playback

The [encoder prices](../../rates.go) charge one additional estimated bit for a rendered tile and two more for a blend. A tile that can reuse the previous image avoids both charges. [Single-worker CPU](rdc/README.md) fell 8.32% on the short pilot and 11.66% on 24 longer clips from different creators. The [dense coefficient study](../archive/hd/dense/README.md) measures where decoding time remains high.

The following earlier studies used the [refinement control](../archive/ideas/scale/refine/README.md) or their named historical builds. The decoder remains compatible with those PATA v1 packets.

## Worker scaling experiment

The separate [encoder-selected band experiment](../archive/hd/balance/README.md) reduced four-worker frame time by 8.57% on the playback pilot and 8.42% on 24 additional videos. It requires an incompatible packet header and slightly larger files. The measurements below use the current PATA v1 format.

## SIMD reconstruction

When an 8×8 block has only a DC coefficient, every pixel gets the same correction. The [pixel code](../../tiles.go) handles two rows together with standard-library SIMD. It separates adjacent bytes into 16-bit lanes to preserve signed addition before clipping. A shorter saturating byte implementation differed for extreme offsets. The [kernel tests](../../tiles_test.go) exercise all 65,536 signed offsets and check the bytes between rows. The two inverse transform passes use local functions for repeated vector loads and stores.

The count at that point stayed at **89 decisions** including validation, workers and alpha. The SIMD code increases function body tokens from 5,686 to 5,767 (+1.4%). It uses a 64-byte local array and adds no persistent state or lookup tables.

| Workers | Old CPU ms/frame | New CPU ms/frame | CPU saved | Clips using less CPU | Old wall ms/frame | New wall ms/frame | Old MiB | New MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 3.789 | 3.637 | 4.0% | 24/24 | 3.789 | 3.637 | 8.84 | 8.85 |
| 2 | 3.956 | 3.794 | 4.1% | 23/24 | 2.183 | 2.092 | 8.98 | 8.97 |
| 4 | 4.572 | 4.420 | 3.3% | 20/24 | 1.489 | 1.453 | 9.02 | 9.04 |

One-worker CPU went from 2.625 to 2.533 ms/frame at 720p and from 4.953 to 4.741 ms/frame at 1080p. The [paired trials](reconstruction.csv) used the same protocol as the [cleanup measurement](#paired-playback-check). Each build ran the 24 opaque pilot clips on disjoint physical cores, then swapped cores and reversed clip and worker order. Each trial reports medians of five warm YUV replays. Memory measures the sampled peak increase in anonymous resident memory. One worker used 4.03% less CPU in trial one and 3.98% less in trial two. The per-clip averages range from 0.06% to 12.24% less CPU. With four workers, four clips used more CPU. The largest increase was 0.033 ms/frame on Lecture_720P-1f22. Its two trials differed in direction.

The same reconstruction code also runs during encoding. Re-encoding all 24 clips reproduced the [original PATA v1 files](../overview/files.csv) byte for byte. Decoded YUV matched the previous decoder with one and four workers. The 20.60% figure comes from the archived 183-video review. The shorter playback pilot still saves 12.74% against MPEG-1 at matched YUV PSNR.

## Decoder cleanup

The [decoder](../../decoder.go) reads explicit frame counts from PATA v1 groups.
Its [complexity report](complexity.csv) counts **89 decisions** and 5,969 function-body
tokens across four files. The count covers group decoding and excludes the indexed
file reader, playback queue and RGBA conversion.

Moving the implementation into the main package preserved all 23 bundled encodes
byte for byte (1,104 frames, 2,182,580 indexed bytes) and their decoded pixels.

### Earlier measurements

The earlier cleanup reduced the shared PATA v1 decoder from 91 decisions and 5,702 function body tokens to 89 decisions and 5,686 tokens.

That cleanup preserved the encoder, packet layout and pixel operations. The [183-video result](../archive/ideas/scale/refine/scores.csv) remains **20.60%** at matched YUV PSNR, computed from 393,008,496 Pata bytes and 494,987,548 estimated MPEG-1 bytes. This is a recalculation from the archived review. On the 24 pilot sources, the same encoder saved 18.16% on the longer windows and 12.74% on the first 30 frames. [Source and window sensitivity](../overview/README.md#longer-windows-and-sensitivity) matters when comparing results.

The larger coefficient tokens remain excluded. With the motion and pixel changes the prototype needed 98 decisions, a new format and a 112 KiB table per decoder. On the [24 longer windows](token-size.csv) it grew from 50,564,840 to 50,815,967 bytes at unchanged YUV squared error, reducing savings to 17.75%.

### Paired playback check

| Workers | Before CPU ms/frame | Current CPU ms/frame | Before wall ms/frame | Current wall ms/frame | Before MiB | Current MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 3.766 | 3.793 | 3.772 | 3.796 | 8.85 | 8.85 |
| 2 | 3.946 | 3.969 | 2.177 | 2.192 | 8.98 | 8.97 |
| 4 | 4.541 | 4.597 | 1.479 | 1.518 | 9.02 | 9.03 |

The [paired measurements](cleanup.csv) show a small CPU increase of 0.7%, 0.6% and 1.2% respectively. The two builds ran simultaneously on disjoint physical cores of a Ryzen 7 5700U. The second trial swapped core sets and reversed clip and worker order. Each entry averages per-trial medians of five warm replays using [cmd/measure](../cmd/measure/main.go) with Go 1.27.4, standard-library SIMD and CGO disabled. Memory is the mean sampled peak increase in anonymous resident memory. Compare within this table because the number of busy cores can affect clocks.

All 24 [pilot files](../overview/files.csv) matched their recorded SHA-256 hashes. All 720 decoded frames matched the previous build by clip SHA-256 over Y, U and V with one and four workers. Every timing trial checked the recorded squared error. The pilot is opaque. Separate tests cover transparency, short groups, decoder reuse and invalid packets.

To recheck the complexity and rebuild the offline comparison from the repository root, run

```sh
export GOEXPERIMENT=simd CGO_ENABLED=0
go run ./bench/cmd/complexity | diff -u bench/hd/complexity.csv -
python3 bench/overview/report.py
```

## Playback CPU and memory

Use **one worker** to minimize total CPU. **Two workers** are a good starting point when frame time matters. Workers share the same pictures. Pass an existing RGBA slice to `Frame.PremultipliedRGBA` or use the borrowed YUV planes directly if the renderer accepts them. Call `Close` when playback ends.

The [paired measurements](resources.csv) cover 24 opaque HD review clips with 30 frames each, on a Ryzen 7 5700U with Go 1.27.4, standard-library SIMD and CGO disabled. Each row averages per-clip medians. CPU includes all threads. Memory is the mean of each process’s largest sampled increase in anonymous resident memory during validation, after loading the compressed input. It includes the reusable output slice for RGBA. Sampling can miss transient peaks.

| Output | Workers | Before CPU ms/frame | CPU ms/frame | Wall ms/frame | Memory MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| YUV | 1 | 3.693 | 3.679 | 3.664 | 8.86 |
| YUV | 2 | 3.804 | 3.770 | 2.082 | 8.92 |
| YUV | 3 | 4.018 | 3.995 | 1.795 | 8.96 |
| YUV | 4 | 4.030 | 4.028 | 1.336 | 9.02 |
| Premultiplied RGBA | 1 | 14.145 | 9.980 | 9.940 | 14.56 |

[Color conversion](../../rgba.go) shares chroma calculations across each pixel pair and skips alpha multiplication for opaque pairs. Decode plus conversion used 29.4% less CPU overall and improved on all 24 clips. Changes for YUV alone were within 1%. Encoded bytes and decoded pixels matched the previous build. These timings exclude texture uploads, rendering, disk I/O and game logic.

The [RGBA playback results](playback.csv) include the paired one-worker run and separate five-replay runs with two and four workers. Each resolution has 12 videos. One 1080p source is 1440 pixels wide. The other 11 are 1920 pixels wide.

| Resolution | Workers | Wall ms/frame | CPU ms/frame | Memory MiB | Slowest clip ms/frame | Worst warm first frame ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 720p | 1 | 6.49 | 6.51 | 9.21 | 10.42 | 13.48 |
| 720p | 2 | 5.67 | 6.92 | 9.37 | 7.90 | 10.91 |
| 720p | 4 | 5.31 | 7.47 | 9.40 | 6.48 | 9.93 |
| 1080p | 1 | 13.39 | 13.45 | 19.92 | 18.81 | 38.46 |
| 1080p | 2 | 11.46 | 13.85 | 20.01 | 14.22 | 26.39 |
| 1080p | 4 | 10.59 | 14.66 | 20.08 | 12.22 | 21.42 |

Three 1080p clips exceeded 16.67 ms per frame on one worker, averaged over each replay. Two workers brought all three below that mark. Individual frames can still miss a 60 Hz deadline. In particular the first frame of a group can take longer, so allow time to prepare the next group.

### Buffer lifetime

The Pata decoder grows to at most four pictures at a fixed padded resolution. A fresh one-frame group needs only one. Short tails keep the warmed pool for replay. Changing padded dimensions releases the previous pictures, which can cause repeated allocations if the same decoder alternates resolutions. Alpha uses at most one visible mask at the current resolution, reused across opaque groups and released if oversized. Releasing references lets Go reclaim buffers on collection. RSS can remain higher.

| Full-size stream | Four pictures | Optional mask | Caller’s RGBA slice |
| --- | ---: | ---: | ---: |
| 1280×720 | 5.27 MiB | 0.88 MiB | 3.52 MiB |
| 1920×1080 | 11.95 MiB | 1.98 MiB | 7.91 MiB |

Each picture uses 1.5 bytes per pixel with height rounded up to a multiple of 16, plus 64 guard bytes per plane. Entropy readers add about 40 KiB for four bands. A separate live heap check used Go’s HeapAlloc after a forced collection with the input packets kept live. With one worker a fresh 1920×1080 one-frame group fell from 12.00 to 3.03 MiB. A four-frame group stayed at 12.00 MiB. After switching from 1920×1080 with alpha to 320×180 opaque, retained heap fell from 13.99 to 0.40 MiB. Four workers were within 0.01 MiB of these results. The [regression tests](../../tiles_test.go) check buffer lifetime and zero warm allocations during alternating opaque and transparent playback.

### Recheck

The [measurement command](../cmd/measure/main.go) reports baseline and peak sampled KiB, cold first-frame ms, YUV squared error and five triples of wall ms/frame, CPU ms/frame and first-frame ms. For the paired comparison, run order alternated by clip and worker count, with five warm YUV replays and three warm RGBA replays. RGBA hashes were checked during validation. Use the [pilot](../ugc/pilot.csv) raw hashes to verify the source windows.

```sh
export GOEXPERIMENT=simd CGO_ENABLED=0
go test -run 'TestDecoderStorage|TestPlaybackAllocations|TestRGBAConversion' -bench 'BenchmarkDecode|BenchmarkPremultipliedRGBA' -benchmem .
mkdir -p bench/runs
go build -o bench/runs/measure-hd ./bench/cmd/measure
bench/runs/measure-hd 2 1920 1080 clip.pata original.yuv --rgba
```

## SIMD and worker scheduling

The [pixel kernel](../../tiles.go) now adds the residual, clips and rounds in SIMD lanes after the inverse transform. Each lane works on one row of the transposed result. Motion prediction writes a full vector to local storage and copies only the visible 8 or 16 bytes. The [worker pool](../../decoder.go) lets the caller take another queued band when it finishes its own. Previously the caller processed one band and the second worker processed three. A frame still waits for all bands before it becomes a reference.

The [paired results](decoder.csv) use the same PATA v1 packets on both builds. Each of the [24 pilot videos](../ugc/pilot.csv) contributes 30 frames, with 12 videos each at 720p and 1080p. The [measurement tool](../cmd/measure/main.go) validates each stream, sets GOMAXPROCS to the worker count and times five warm replays. Each entry below averages the per-video medians. CPU time includes all threads. The order of the two builds alternated by video. Tests ran on a Ryzen 7 5700U with Go 1.27.4, CGO disabled and the default 128-bit SIMD width on this machine.

| Workers | Before ms/frame | After ms/frame | Time saved | Before CPU ms/frame | After CPU ms/frame | Faster clips |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 4.166 | 3.677 | 11.7% | 4.181 | 3.690 | 24/24 |
| 2 | 3.661 | 2.091 | 42.9% | 4.689 | 3.789 | 24/24 |
| 3 | 2.291 | 1.804 | 21.2% | 4.686 | 4.003 | 24/24 |
| 4 | 1.499 | 1.338 | 10.7% | 4.550 | 4.036 | 22/24 |

The CSV also includes warm first-frame latency and the increase in anonymous resident memory during validation. The comparison starts from the 80-decision decoder after the shared layout cleanup. The updated code has 86 decisions. Packet bytes and decoded YUV matched across the pilot. Four-worker playback took 0.015 ms/frame longer on CoverSong_720P-60d3 and 0.003 ms/frame longer on LyricVideo_720P-1c89. Four independent bands limit parallelism, and a busy band can still determine frame time.

## Earlier eight-candidate results

The following historical results use the eight-candidate experiment.

The [full 183-video review](../archive/hd/full/README.md) measured 15.56% savings. The original 48-window study follows.

The new encoder saved **15.82% against MPEG-1 at matched YUV PSNR**, up from 9.23% with the layout control. It still takes one pass over the pictures. The same 80-decision layout player reads both outputs. No decoder code, packet fields, encoder options or group boundaries changed. This experimental build costs **2.41× the encoder CPU** of the layout control.

## Full-window results

The 48 excerpts contain 4,385 frames. Each row compares total bytes against MPEG-1 at each encoder's own measured quality. Groups overlap.

| Excerpts | Count | Layout saving | Pata saving |
| --- | ---: | ---: | ---: |
| All | 48 | 9.23% | **15.82%** |
| 720 lines | 24 | 11.87% | **17.83%** |
| 1080 lines | 24 | 7.53% | **14.52%** |
| Development sources | 24 | 4.60% | 11.23% |
| Outside development | 24 | 15.63% | 22.16% |
| Highest motion quarter | 12 | 3.11% | 10.24% |
| Lowest motion quarter | 12 | 27.84% | 33.14% |
| Gaming | 4 | 10.04% | 14.54% |

The new encoder produced 89,451,818 bytes against 92,128,838 for the control, a **2.91% direct reduction** at the same q26 setting. Mean YUV PSNR rose from 39.513 to 39.644 dB. Mean luma PSNR rose from 38.395 to 38.500 dB. The estimated MPEG-1 totals therefore differ, rising from 101,492,387 to 106,263,510 bytes. The 6.60 percentage point improvement includes both size and quality effects.

- 41 excerpts got smaller, 33 maintained or improved PSNR, and 26 did both. The largest PSNR drop was 0.36 dB on Animation_1080P-58d3.
- 45 of 48 beat MPEG-1, up from 39. Median savings rose from 22.43% to 29.52%. Eight reached 40%, up from four. Gaming_1080P-66d2 still cost 26.15% more than MPEG-1. Sports_1080P-7584 and Sports_720P-2c06 cost 9.27% and 9.71% more.
- The [extended two-pass reference](../archive/rebuild/reference/points.json) saved 16.98% on these same windows from its archived measurements. That encoder can use quadrant overrides absent from the smaller layout.
- The separate 23-clip 320×180 regression suite went from 2,361,398 to 2,356,174 bytes and from 34.83 to 35.18 dB. The six alpha diagnostics passed. A four-worker layout player and single-worker Pata build produced identical YUV hashes on Gaming_720P-493e and NewsClip_1080P-2eb0. Decode speed was not measured in this comparison.

## Encoder changes

1. [Motion search](../../search.go) checks diagonal displacements and starts from the last anchor vector at the same location. Shorter intervals also try scaled vectors.
2. [Bit estimates](../../rates.go) learn from the flags, joint coefficient symbols and nonzero tails emitted by earlier bands in the group. Each candidate compares the cost of sending motion alone with the cost of adding residuals.
3. [Quantization](../../rates.go) uses a bounded trellis. For each potential nonzero it compares the nearest magnitude, a smaller one, skipping coefficients and ending the block. The cost of a bit uses the same sample-error units in all three planes.
4. [Tile selection](../../encoder.go) rechecks eight half-pixel neighbors of the winning prediction on expensive tiles. This step spends extra encoding time on motion choices with cheaper residuals. It preserves the existing single vector per tile.

## Scope and protocol

Within each of 12 categories and two heights, sort eligible [review windows](../ugc/windows.csv) by SHA-256 of the video ID and take the first two. Only the first 30 frames of the first source in each pair were used for development. The second source in each pair checks transfer within the review set. The 55 reserved sources were untouched. The 1080-line set includes three 1440×1080 clips and 21 at 1920×1080. All 720-line clips are 1280×720.

The final run used complete 2–4 second windows, the default 30-frame limit and unpadded tails. The [matching protocol](../ugc/protocol.md) chooses the smaller MPEG-1 estimate from zero and two B-frames. Both modes had measured brackets on all 48 windows for both encoders. The run reused verified MPEG-1 measurements for identical raw SHA-256, geometry, B-frame count and quantizer, adding eight measurements with FFmpeg 7.0.2. Both Pata encoders were run and decoded on every window. CPU is summed process time around encoding alone with one Go scheduler thread per job on a Ryzen 7 5700U. Separate concurrent batches make the timing ratio approximate.

These previously compressed, opaque 30 fps excerpts cover a single operating point. Four gaming videos provide limited evidence about game footage. PSNR does not establish perceived quality. The full review reports its own results.

## Recompute the earlier study

```sh
python3 bench/archive/hd/report.py | diff -u bench/archive/hd/summary.csv -
```

See the [current review](review/README.md) for the full encoder verification.
