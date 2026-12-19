# Pata benchmark · 19 December 2026

## Where Pata fits

**Pata averaged 0.96 ms per 720p frame** with four workers on a Ryzen 7 5700U. That took **17% less time than H.264 and 38% less than VP9**. On one worker, all 2,160 measured 720p deliveries fit within a 60 Hz frame interval (16.67 ms).

| Software decoder | 720p · 1 worker | 720p · 4 workers | 1080p · 1 worker | 1080p · 4 workers |
| --- | ---: | ---: | ---: | ---: |
| **Pata** | **2.39 ms** | **0.96 ms** | **4.27 ms** | **1.52 ms** |
| H.264 | 2.85 ms | 1.16 ms | 4.64 ms | 1.83 ms |
| VP9 | 2.93 ms | 1.54 ms | 4.42 ms | 2.05 ms |
| MPEG-1 | 0.77 ms | 0.76 ms | 1.59 ms | 1.65 ms |
| MPEG-2 | 0.78 ms | 0.29 ms | 1.66 ms | 0.77 ms |

These are [mean times per YUV frame](summary.csv) over 12 opaque clips per resolution on Linux. We timed Pata in Go and FFmpeg through Python, including call overhead. The worker counts are requests. Individual decoders can use fewer threads.

- **For loops**, Pata delivered the first frame after a warm restart in a median 2.21 ms at 720p with four workers. H.264 took 7.91 ms and VP9 took 9.04 ms. Average peak memory growth was 5.77 MiB, 23.16 MiB and 11.15 MiB respectively.
- **For smaller game assets**, Pata saved 22% over MPEG-1 and 23% over MPEG-2 at matched YUV PSNR on the 720p clips. Both MPEG decoders were faster at 720p. H.264 and VP9 made smaller files than Pata.
- **For 1080p60 cutscenes**, [two workers with preloading](#two-slot-playback-at-1080p60) delivered every scheduled picture in the buffered test.

## Test coverage

| Question | Footage | Measurements |
| --- | --- | --- |
| How do the software decoders compare? | 24 fixed excerpts, 12 per resolution, 30 frames each | New timings, memory and size checks. 720 unique frames × 6 warm replays × 12 configurations |
| Does buffered Pata keep up at 60 Hz? | 24 opaque 1080p excerpts from the [48-video timing set](../hd/pacing/README.md), 1,301 frames in 51 groups | New playback traces, four passes per worker count |
| Does Pata reach 20% savings over MPEG-1? | [183 longer review windows](../hd/review/README.md), 16,214 frames | Earlier compression results only. No new timings on these windows |

These sets overlap. [Source coverage](../README.md#which-videos-do-these-numbers-cover) describes the windows. The [interactive report](#rebuild-the-report) filters the software comparison by clip, resolution, frame rate and worker count.

## Software decoding to YUV

The [measurements](summary.csv) cover real files from 1,594.08 MB of raw YUV. Size, quality, mean wall time, CPU time, memory and first frame use all 24 excerpts. Each p99 and count above 10 ms uses **2,160 frame deliveries per resolution**. CPU is process time per frame across all workers. First is the median warm restart. Memory is the mean peak sampled anonymous growth. The worker column is the requested count. A codec may use fewer threads.

| Decoder | Workers | MB | Raw % | PSNR dB | VMAF | Mean ms | CPU ms | MiB | First ms | P99 ms 720p / 1080p | Over 10 ms 720p / 1080p | Decisions |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Pata | 1 | 17.49 | 1.097 | 39.40 | 92.24 | 3.33 | 3.33 | 8.82 | 6.84 | 12.73 / 27.04 | 27 / 271 | 89 |
| Pata | 2 | 17.49 | 1.097 | 39.40 | 92.24 | 1.93 | 3.46 | 8.95 | 3.93 | 7.76 / 16.28 | 6 / 61 | 89 |
| Pata | 4 | 17.49 | 1.097 | 39.40 | 92.24 | 1.24 | 3.72 | 9.00 | 2.33 | 4.72 / 9.22 | 0 / 13 | 89 |
| MPEG-1 | 1 | 20.45 | 1.283 | 39.47 | 92.41 | 1.18 | 1.18 | 6.65 | 3.12 | 2.56 / 4.35 | 0 / 0 | 695 |
| MPEG-1 | 4 | 20.45 | 1.283 | 39.47 | 92.41 | 1.20 | 1.20 | 6.67 | 3.07 | 2.52 / 4.76 | 0 / 0 | 695 |
| MPEG-2 | 1 | 20.70 | 1.299 | 39.45 | 92.64 | 1.22 | 1.22 | 6.66 | 3.19 | 2.58 / 4.65 | 0 / 0 | 695 |
| MPEG-2 | 4 | 20.70 | 1.299 | 39.45 | 92.64 | 0.53 | 1.63 | 6.68 | 1.25 | 1.23 / 2.40 | 0 / 0 | 695 |
| PFV | 1 | 191.82 | 12.033 | 39.21 | 92.36 | 10.58 | 10.57 | 11.17 | 16.07 | 27.65 / 63.45 | 668 / 903 | 96 |
| H.264 / MP4 | 1 | 13.10 | 0.822 | 39.40 | 90.06 | 3.74 | 3.73 | 15.97 | 14.48 | 15.33 / 20.31 | 59 / 166 | 3051 |
| H.264 / MP4 | 4 | 13.10 | 0.822 | 39.40 | 90.06 | 1.50 | 4.36 | 33.92 | 9.64 | 10.34 / 12.54 | 22 / 50 | 3051 |
| VP9 / WebM | 1 | 12.24 | 0.768 | 39.45 | 89.73 | 3.68 | 3.67 | 9.58 | 8.41 | 12.50 / 19.02 | 63 / 209 | 2011 |
| VP9 / WebM | 4 | 12.24 | 0.768 | 39.45 | 89.73 | 1.80 | 4.21 | 17.35 | 9.04 | 13.58 / 18.47 | 26 / 92 | 2011 |

Each interval runs until the next frame becomes available, including restart at the beginning and drain at the end. At 720p the slowest four-worker Pata delivery took **8.98 ms**. At 1080p, 67, 18 and 0 deliveries exceeded 16.67 ms with one, two and four workers respectively. The four-worker maximum was 13.67 ms. The two-worker p99 alone hides those 18 slow deliveries. The player below can decode ahead.

Pata uses 2.83 times the single-worker CPU of MPEG-1 here. Using four workers reduces latency and increases CPU time. See [RGBA conversion](../hd/README.md#playback-cpu-and-memory) and [alpha tests](../alpha.md) for separate measurements.

## Compression at Pata’s PSNR

The table above uses the real reference files selected for the original reference comparison. This table estimates reference bytes at **each Pata clip’s** YUV PSNR. Positive savings mean smaller HD files. The comparison uses summed bytes on matched clips only.

| Reference | Matched | Pata MB | Estimated reference MB | Pata wins | Savings | 720p | 1080p |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| MPEG-1 | 24 / 24 | 17.490 | 20.000 | 22 | 12.55% | 22.08% | 3.65% |
| MPEG-2 | 24 / 24 | 17.490 | 20.374 | 22 | 14.16% | 23.45% | 5.47% |
| PFV | 21 / 24 | 11.845 | 99.938 | 21 | 88.15% | 85.19% | 89.64% |
| H.264 / MP4 | 24 / 24 | 17.490 | 12.945 | 7 | -35.11% | -18.92% | -50.63% |
| VP9 / WebM | 24 / 24 | 17.490 | 12.195 | 0 | -43.41% | -21.14% | -66.58% |

The only MPEG-1 losses were `Gaming_1080P-66d2` and `Sports_1080P-7584`. Together they cost Pata about 1.04 MB extra. Both are included. PFV could not bracket Pata quality for that gaming excerpt, `LiveMusic_720P-267b` and `Vlog_720P-11c5`. We kept all three in software timing and omitted them from PFV interpolation. PSNR does not ensure perceptual equivalence. VMAF and float SSIM come from the previously verified encodes and were independent of tuning.

The earlier 183-video review reached **20.43%** aggregate savings over MPEG-1, 18.79% at 720p and 21.35% at 1080p. Its median saving was 29.77%. A creator bootstrap across 170 groups gives a central 95% range of 18.13–23.21% (5,000 draws, seed 421). The 20% target remains sensitive to content. The shorter pilot has one startup per 30 frames and a different mix of footage. It cannot isolate the effect of duration.

## Two-slot playback at 1080p60

The [Pata player](../hd/startup/ownership/README.md) now hands YUV directly to the two presentation slots. It copies alpha when present. A previous paired test measured a drop in median Go allocations per opaque clip from 17.97 to 14.99 MiB. Synchronous decoder memory in the table above excludes the player.

Each [row](buffered.csv) covers 22 videos at 1920×1080 and two at 1440×1080, four passes, 96 starts and **5,108 post-start intervals**. The harness captures [each tick](buffered) with a CPU copy to a mock texture and 4 ms of simulated game work. CPU includes those costs.

| Workers | Start p50 ms | Gap p99 ms | Gap p99.9 ms | Worst gap ms | Repeats | Tick p99 ms | Worst tick ms | CPU overruns | CPU ms/frame |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 25.49 | 18.39 | 21.64 | 33.31 | 4 | 6.98 | 14.64 | 0 | 8.00 |
| 2 | 15.76 | 17.78 | 18.10 | 19.54 | 0 | 5.63 | 10.48 | 0 | 8.39 |
| 4 | 10.49 | 17.80 | 18.07 | 18.44 | 0 | 5.63 | 6.63 | 0 | 9.31 |

Gaps measure time between successful polls including retries. The 60 Hz clock and wake jitter affect those gaps. A tick starts at its scheduled wake and ends after the CPU work. An empty poll repeats the previous picture. An overrun means finishing after the next scheduled refresh. Two workers left at least 6.19 ms of CPU margin and four left 10.04 ms. This test excludes GPU upload, actual presentation, audio and disk I/O. A full game on slower hardware still needs validation.

## Measurement details

- The [24 pilot hashes](../ugc/pilot.csv) identify 30 consecutive frames starting at each [fixed window](../ugc/windows.csv) offset. All 720 frames were verified at native resolution, 8-bit YUV420 and 30 fps. One 1080-line source is 1440 pixels wide. No upscaling or frame duplication. The [source manifest](../ugc/manifest.csv) contains the credits. No media is redistributed.
- Go 1.27.4 with GOEXPERIMENT=simd, CGO disabled, q26. Current Pata encodes matched the motion SHA-256 and squared error in [the encoder comparison](../hd/rdc/clips.csv). [Additional measurements](motion.csv) hold VMAF, float SSIM, visible pixel hashes and older memory samples for these files. The 183-clip numbers come from the earlier study. All fresh results use one independent 30-frame group per source.
- FFmpeg 7.0.2 encoded the reference videos with a single thread. MPEG-1 and MPEG-2 used closed groups, scene cut insertion disabled, RD macroblock decisions, trellis 2, zero or two B-frames and integer q from 2 to 31. H.264 used x264 medium with scene cuts disabled in MP4. VP9 used libvpx good, cpu-used 3, zero target bitrate, minimum key interval 30 in WebM. Both use integer CRF search. File sizes include containers where present. PFV used pfv-rs 0.2.2 at 06f380f6, an initial I-frame followed by P-frames and quality settings 0–10.
- Search targeted each Pata clip's PSNR from total squared error on all visible YUV samples. Between adjacent settings, log bytes were interpolated linearly in PSNR. For MPEG, the smaller valid estimate selected the B-frame setting. The [original points](search.csv), [MPEG-1 additions](../hd/rdc/extra.csv) and [eight new measurements](hd-search.csv) bracket the Pata targets without extrapolation. The [selected files](files.csv) record real file hashes, YUV error and default-model FFmpeg libvmaf scores across all frames.
- Linux amd64, Ryzen 7 5700U. [Per-frame trials](frames.csv.gz) use a [Go timer](../cmd/decode/main.go) for Pata and a [Python harness](reference.py) calling libavcodec 62.11.100 and single-threaded libpfvdec 571b08de. Reference intervals include Python and native-call overhead. The harness demuxes into resident packets before timing, sends packets and receives one frame at a time, including flush. The untimed reference pass checks decoded squared error. All file hashes matched the selected encodes except WebM, where container IDs can change. All 24 WebM files matched size and decoded squared error. Go replays check decoded hashes across worker counts.
- The [collector](collect.py) shuffles configurations once and swaps CPU sets for trial two. Two serial job queues run concurrently on disjoint physical cores, starting on CPUs 0 and 8 with additional workers on successive even CPUs. Six warm replays contribute every frame interval. Mean wall and CPU times use all frames. First ms is the median of per-clip median warm restart times. P99 is the nearest rank of pooled intervals, with no trimming or averaging of percentiles. The 10 ms count uses a strict greater-than comparison. Each individual clip has only 180 warm observations.
- [New memory and cold-start measurements](memory.csv) use a separate process per clip and configuration with input resident. Memory is the mean maximum sampled rise in anonymous resident KiB at frame outputs from the baseline just before decoder construction. It can miss transient peaks. One MB is 1,000,000 bytes and one MiB is 1,048,576 bytes.
- Decisions count source-level branches, loops, cases, short-circuit operators and applicable ternaries. The [Go tool](../cmd/complexity/main.go) covered the seven core decoder files at the time of this run, including validation, alpha and workers. See the [current counts](../hd/README.md#decoder-cleanup) for Pata. RGBA conversion adds 15 separately. [Reference counts](reference-complexity.csv) cover selected FFmpeg 8.0 and PFV files and exclude framework, headers, generic DSP, assembly and the PFV playback clock. MPEG-1 and MPEG-2 share source files. These counts cover different scopes across languages.

## Rebuild the report

From the repository root, run the following with Python 3.10 or later.

```sh
python3 bench/overview/report.py
```

Open `bench/runs/overview.html` locally. The script verifies the matched estimates and PSNR, repeats the creator bootstrap and rebuilds the summary and interactive tables from saved measurements. It does not download footage or rerun external encoders.

### Collect new frame timings

The replay tool requires Linux, eight physical cores numbered as above, PyAV 16.0.1 from a wheel with bundled FFmpeg, NumPy and the shared library for libpfvdec. Only the external references use those native libraries. Pata stays pure Go. Use a scratch directory named by `WORK` with `raw/ID.yuv` and the exact files under `media/` for the 24 pilot IDs. File suffixes are listed in [collect.py](collect.py). For Pata, use the raw group bytes from `pata.EncodeGroup` as `ID.pata` so the timing harness checks the pinned group hash. No test footage is included in this directory.

```sh
export GOEXPERIMENT=simd CGO_ENABLED=0 OPENBLAS_NUM_THREADS=1 PFV_LIB="$WORK/libpfvdec.so"
out="$WORK/new"
mkdir -p "$out"
go build -o "$WORK/current" ./bench/cmd/decode
go build -o "$WORK/measure" ./bench/cmd/measure
python3 bench/overview/collect.py "$WORK" "$out/frames.csv.gz"
python3 bench/overview/memory.py "$WORK" "$out/memory.csv"
python3 bench/overview/extend.py "$WORK/raw" > "$out/hd-search.csv"
python3 bench/overview/buffered.py bench/runs/packets "$out/buffered"
```

The buffered timer builds the current player in a temporary directory. Its [instrumentation patch](trace.patch) records frame readiness and simulates a CPU upload. It requires `patch`.

The extra curve measurements require FFmpeg 7.0.2. The buffered run uses the separate 1080p [packet set](../hd/encoding/README.md). To review a repeat, substitute the new data files and buffered directory in a scratch checkout, rerun the report, then run `python3 -m unittest discover -s bench/overview`.

## Decoder complexity and bitrate

The [codec map](../../branding/codec-map.svg) compares the 24 one-second excerpts at **each clip’s Pata YUV PSNR**. Pata contributes its measured video group sizes. For the other codecs, the chart sums the interpolated byte estimates described above, multiplies by eight and divides by 24 seconds. It includes MP4 or WebM overhead where present. The chart excludes audio, repetitions, the 183-clip review and any codec without a full set of matches. MPEG-1 represents the shared MPEG-1/2 decoder.

| Video | Matched bitrate | Decoder decisions |
|---|---:|---:|
| VP9 | 4.07 Mb/s | 2,011 |
| H.265 | 4.15 Mb/s | 2,731 |
| H.264 | 4.31 Mb/s | 3,051 |
| **Pata** | **5.83 Mb/s** | **89** |
| MPEG-1 | 6.67 Mb/s | 695 |

Decisions are a proxy for implementation complexity. Count each `if`, loop, non-default case, short-circuit operator and C ternary in the selected function bodies. The [Pata count](../hd/complexity.csv) covers Go video decoding, including workers, validation and optional alpha. The [FFmpeg 8.0 counts](reference-complexity.csv) cover codec-specific C files plus selected shared parsing routines. They exclude headers, included templates, framework code, separate DSP routines and assembly. Preprocessing can expand one macro many times. The counts depend on language, feature coverage and file selection. They cannot predict CPU cost or rank the inherent difficulty of a standard.

H.265 adds [rate measurements](hevc-search.csv) and source counts only. It has no playback timings in this test. FFmpeg 7.0.2 with libx265 3.5+1-f0c1022b6 encoded 8-bit YUV420 in MP4 at preset medium, GOP 30, one frame thread, no thread pool and scene cuts disabled. The search bisects integer CRF 0–51 until consecutive settings bracket the Pata error. The [measurement script](hevc.py) checks each 30-frame window against its saved SHA-256 before encoding.

### Rebuild the chart

Run `python3 bench/overview/codec_map.py` from the repository root to regenerate the SVG from saved data using only Python 3.10 or later. To repeat just the HEVC search, provide FFmpeg and NumPy. The following optional commands fetch the 24 [pinned sources](../ugc/manifest.csv) into a scratch directory (about 1.29 GB) and compare the new results with the saved ones.

```sh
work=$(mktemp -d)
tail -n +2 bench/overview/motion.csv | cut -d, -f1 | while read -r id; do
  python3 bench/ugc/fetch.py "$work" --id "$id" || exit 1
done
python3 bench/overview/hevc.py "$work" > "$work/hevc-search.csv"
diff -u bench/overview/hevc-search.csv "$work/hevc-search.csv"
```

### Recount the decoders

Use the [Go counter instructions](../hd/README.md#decoder-cleanup) for Pata. For FFmpeg use a scratch copy of the [8.0 sources](https://ffmpeg.org/releases/ffmpeg-8.0.tar.xz) (SHA-256 `b2751fccb6cc4c77708113cd78b561059b6fa904b24162fa0be2d60273d27b8e`). Set `FFMPEG_SRC` to the absolute path of the extracted directory. The recorded environment used Linux x86-64, GCC 11.4.0, Python 3.10, tree-sitter 0.26.1 and tree-sitter-c 0.24.2.

Configure HEVC separately so its conditional code in `h2645_sei.c` does not inflate H.264’s count and vice versa. The [counter](count_ffmpeg.py) uses GCC line markers to isolate each translation unit and records the source hash and decision breakdown per file.

```sh
work=$(mktemp -d)
for decoders in mpeg1video,mpeg2video,h264,vp9 hevc; do
  (cd "$FFMPEG_SRC" && bash configure --disable-all --disable-autodetect \
    --disable-asm --disable-doc --disable-programs --disable-network \
    --enable-avcodec --enable-decoder="$decoders") || exit 1
  python3 bench/overview/count_ffmpeg.py "$FFMPEG_SRC" > "$work/$decoders.csv"
done
cat "$work/mpeg1video,mpeg2video,h264,vp9.csv" > "$work/ffmpeg.csv"
tail -n +2 "$work/hevc.csv" >> "$work/ffmpeg.csv"
grep -v '^pfv,' bench/overview/reference-complexity.csv | diff -u - "$work/ffmpeg.csv"
```
