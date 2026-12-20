# Pata benchmark

## Which videos do these numbers cover?

Use the [codec comparison](overview/README.md) for side-by-side playback and file sizes. Its 24 videos contribute 30 frames each. The [current Pata encoder](hd/rdc/README.md) saved **12.55%** against MPEG-1 at matched YUV PSNR on those same excerpts.

| Question | Videos | Source frames | 720p | 1080p |
| --- | ---: | ---: | ---: | ---: |
| [How do the codecs compare?](overview/README.md) | 24 | 720 | 12 videos, 360 frames | 12 videos, 360 frames |
| [Did a decoder change help Pata?](hd/pacing/README.md) | 48 | 2,652 | 24 videos, 1,351 frames | 24 videos, 1,301 frames |
| [How fast does Pata encode?](hd/encoding/README.md) | 48 | 2,652 | 24 videos, 1,351 frames | 24 videos, 1,301 frames |
| [How much does Pata save across the full review?](hd/review/README.md) | 183 | 16,214 | 99 videos, 8,658 frames | 84 videos, 7,556 frames |

The 48-video timing study uses the same 24 short excerpts plus [24 different videos](hd/rdc/longmotion.csv) with 1,932 frames across longer excerpts. Those extra videos exercise more group starts. The full review includes all 48 sources and uses the complete 60–120 frame review window for each of its 183 videos. It measured **20.43%** aggregate savings against matched MPEG-1. We have no p99 for that full set.

Each timing replay repeats the same source frames. For example, a 720p row in the codec comparison has 360 source frames × 6 replays = 2,160 timings. The final paired decoder experiment used 12 replays per build instead.

## Where to look

- [Overview](overview/README.md) compares codecs. [HD](hd/README.md) covers the current implementation, including [compression](hd/review/README.md), [frame timing](hd/pacing/README.md) and [Zig and browser checks](hd/zig/README.md).
- [Commands](cmd/) contains the benchmark tools. The public CLI lives in [cmd/pata](../cmd/pata/).
- [Sample sources](sources.csv), [notices](notices/) and [review windows](ugc/README.md) document the inputs. [Alpha diagnostics](alpha.md) cover transparent video.
- [Archived studies](archive/README.md) contain earlier measurements and offline analyses. Generated files belong in `bench/runs/`.

## Run

Use the Go environment in the [Pata guide](../GUIDE.md#playback-in-go). Run from the repository root.

```sh
go run ./bench > results.csv
go run ./bench -group 24 > comparison-pata.csv
go run ./bench -native download -only Johnny_1280x720_60
go run ./bench -group 24 -native download > hd.csv
```

The final CSV column `p99_ms` uses nearest rank across all frame intervals in five warm replays. Each interval ends at a display callback and includes group startup or finalization where applicable. The first two commands work offline. The third downloads one 720p prefix. The fourth retrieves all HD prefixes, about 3.02 GB transferred in total. It uses HTTP range requests and processes one clip at a time without saving HD footage. To regenerate a sample from a local original or export native data for another codec, run

```sh
go run ./bench/cmd/prepare -from /path/to/y4m -only Johnny_1280x720_60 -native
go run ./bench -native bench/runs -only Johnny_1280x720_60
```

The optional `-save bench/runs` benchmark flag writes the input YUV and Pata bytes. For example, on Linux, use the following to measure one resident stream in a fresh process.

```sh
go run ./bench -save bench/runs -only Johnny_1280x720_60
go run ./bench/cmd/measure 1 320 180 bench/runs/Johnny_1280x720_60.pata bench/runs/Johnny_1280x720_60.yuv
```

This prints baseline and peak anonymous KiB, first output in milliseconds and squared error, followed by five triples of wall milliseconds per frame, CPU milliseconds per frame and restart milliseconds.

## Variable-length regression check

Run `go run ./bench -group 15`, then repeat with 24 and 30. This checks that the encoder and both decoder worker counts preserve all 48 frames across different group boundaries. All runs use the same 23 excerpts and quantizer. The [per-clip measurements](results/group-length.csv) include each encoded size and the PSNR over all visible samples.

| Group limit | Actual frames per group | Total bytes | Mean PSNR |
|---:|---|---:|---:|
| 15 | 15 + 15 + 15 + 3 | 2,744,286 | 35.23 dB |
| 24 | 24 + 24 | 2,497,644 | 35.09 dB |
| 30 | 30 + 18 | 2,507,020 | 35.12 dB |

Do not use these figures to choose a restart interval. Every 15-frame run pays for four independent starts, including a final group of just three frames. Both other runs pay for two. The results describe these exact partitions at fixed quantization.

A separate evaluation should take lengths from the source dataset or actual game assets before choosing any candidate intervals. Measure bytes at matched quality, buffering, and seek cost. Keep the last group intact even when it contains only one frame.

## Selection and rights

The [manifest](sources.csv) records 23 sources from the [AOM test archive at Xiph](https://media.xiph.org/video/aomctc/test_set/). We took frames 0 through 47 at the original cadence in each case. Selection used matching public-domain, CC0, CC BY or CC BY-SA notices and 8-bit 4:2:0 landscape inputs at 1280×720 or 1920×1080. No scores were used to select excerpts. The Skater227 header indicates 10-bit samples. WalkingInStreet is portrait despite its filename. Neither fits this rule.

There are five A2, two A3, two B1, four B2 and ten E clips. Class E contains previously processed material. WorldCup and WorldCup_far are related, as are the two news intros. The suite contains little gameplay and has no claim to 23 independent titles. This is a short regression suite derived from published sources. It does not reproduce the [full AOM common test conditions](https://aomedia.org/docs/CWG-F384o_AV2_CTC_v8.pdf). The separate [A3/B1/B2 inventory](aom-ctc-v8.csv) records candidates and restrictions. GamingVideoSET is excluded. Its large download includes encrypted reference archives.

### Media attribution

Each .y4m.gz file in [samples](samples) is paired by stem with the source credit and terms in [notices](notices). The manifest links to the original file and notice. Changes consist of excerpting, independently averaging square blocks on each plane (4×4 at 720p, 6×6 at 1080p, nearest integer with ties up), and packaging at 320×180 in Y4M with gzip. There is no frame skipping or lossy intermediate encoding. The output uses a common C420jpeg tag with no extra chroma resiting. Retain the credits and changes with copies. The derivatives use the corresponding [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) or [CC0](https://creativecommons.org/publicdomain/zero/1.0/) terms as identified in the notices. WorldCup is treated as BY-SA per the license text despite its inconsistent link. Johnny and KristenAndSara carry public-domain notices. No endorsement is implied.

The full-file MD5 values are publisher metadata. A range download cannot verify a whole-file checksum. The two SHA-256 values cover exactly 48 concatenated planar frames at native and compact sizes, excluding file and frame headers. The preparation command checks both. Keep experimental outputs outside the samples folder.

## Compact results

This snapshot uses 24-frame groups. The current default is 30 frames. The [controlled comparison](encoder-audit.md) includes MPEG-1 results for the same sources at native resolution.

These are the [per-clip results](results/comparison.csv) on a Ryzen 7 5700U running Linux amd64. Encoding used two closed 24-frame groups at a nominal 24 fps for the reference comparisons. The CPU column is process time per frame. Anonymous memory and first-frame latency are medians. Sizes are totals and the other columns are means across equal-length clips.

| Decoder | Bytes | Raw % | PSNR dB | Wall ms/frame | CPU ms/frame | MiB | First ms | Decisions |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Pata ×1 | 2,497,644 | 2.62 | 35.09 | 0.211 | 0.211 | 0.62 | 0.76 | 99 |
| Pata ×4 | 2,497,644 | 2.62 | 35.09 | 0.112 | 0.269 | 0.80 | 0.83 | 99 |
| MPEG-1 | 2,736,606 | 2.87 | 35.08 | 0.054 | 0.054 | 0.48 | 0.50 | 695 |
| MPEG-2 | 2,814,844 | 2.95 | 35.09 | 0.056 | 0.056 | 0.48 | 0.52 | 695 |
| PFV | 10,005,478 | 10.49 | 35.15 | 0.276 | 0.276 | 0.47 | 0.69 | 96 |
| H.264 / MP4 | 1,727,847 | 1.81 | 35.11 | 0.212 | 0.212 | 2.33 | 2.06 | 3051 |
| VP9 / WebM | 1,696,547 | 1.78 | 35.10 | 0.260 | 0.260 | 0.65 | 1.11 | 2011 |

Pata used 8.73% fewer bytes than MPEG-1 in aggregate and was smaller on 18 of 23 inputs. Single-worker decoding took about 3.9 times as long. Both goals remain open.

The offline command benchmarks Pata. The reference snapshot used separate external tools from the research workspace. The FFmpeg 7.0.2 encodes used one thread, GOP 24, MPEG-1/2 with zero or two B frames, closed GOP, scene threshold 1000000000, RD macroblock decisions and trellis 2. The MPEG groups were encoded separately and concatenated. x264 used medium with scene detection off. libvpx-vp9 used good, cpu-used 3, zero target bitrate and keyint_min 24. PFV used pfv-rs with an I frame every 24 frames. Each selected file had the nearest PSNR among settings searched for that input. The CSV lists the exact settings, with m12 meaning MPEG-1 with two B frames. The largest absolute PSNR gaps were 0.35 dB for MPEG-1 and 0.68 dB for PFV. Sizes include video container overhead. PSNR uses squared error over all visible Y, U and V bytes weighted by sample count.

The comparison used three fresh processes per case with the median of five warm passes in each and the median across processes. The caller ran on CPU 0 and the four-worker configuration used CPUs 0, 2, 4 and 6. File I/O, demuxing, color conversion and rendering are excluded. Memory is the largest observed increase in anonymous RSS sampled at frame outputs. Decoder and worker startup are included in first output. Reference playback used libavcodec 62.11.100 and single-threaded libpfvdec. Reference decision counts come from the earlier source audit of selected codec files. They exclude shared framework and DSP code, so compare them cautiously. The external timing harness is outside this Go repository.

## Native HD check

The [native results](results/native.csv) use the same 48 frames per source. Single-worker and four-worker output hashes matched on every input. These are Pata-only checks. Jobs overlapped, and timings are indicative. The 720p and 1080p sets contain different sources and cannot establish how performance scales on the same content.

| Source | Clips | Raw % | PSNR dB | 1 worker ms/frame | 4 workers ms/frame |
|---|---:|---:|---:|---:|---:|
| 720p | 5 | 0.72 | 39.12 | 1.95 | 0.83 |
| 1080p | 18 | 2.24 | 37.02 | 8.55 | 3.31 |
