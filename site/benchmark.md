# Benchmark

Pata used 20.43% fewer bytes than MPEG-1 across 183 HD clips at matched YUV PSNR. The median saving per clip was 29.77%.

## File size

The [compression review](../bench/hd/review/README.md) covered 16,214 frames. Pata used **393.26 MB** against an estimated **494.25 MB** for MPEG-1. Pata produced smaller video streams on 178 of 183 clips. The comparison covers video alone.

| Footage | Clips | Total saving | Median saving |
|---|---:|---:|---:|
| **All** | **183** | **20.43%** | **29.77%** |
| 720p | 99 | 18.79% | 29.94% |
| 1080p | 84 | 21.35% | 29.75% |
| Gaming | 33 | 17.42% | 21.91% |
| Animation | 28 | 21.78% | 30.86% |
| Sports | 11 | 14.23% | 25.16% |

For each clip, the benchmark estimated the size of an MPEG-1 encode at Pata’s PSNR by interpolating between measured settings. It tried both zero and two B-frames and kept the smaller estimate. Matching this error metric still leaves room for [visible differences](quality.md).

The results depend on the footage and encoder. See the [individual HD results](../bench/hd/review/scores.csv) for all five clips that grew.

## Decoder complexity

How much code does it take to decode a frame? We counted decisions in the Go and FFmpeg decoder sources and compared bitrate on **24 one-second HD excerpts**. Each reference encoder was matched to Pata’s YUV PSNR on each excerpt.

![Pata averaged 5.83 Mb/s with 89 decoder decisions. MPEG-1 had 695 decisions. VP9, H.265 and H.264 had over 2,000 each at lower bitrates.](../branding/codec-map.svg)

Farther left means fewer bits per second. Each step up means ten times as many decisions. These include branches, loops, non-default cases, short-circuit operators and C ternaries. The count depends on which files and features an implementation includes. MPEG-1 shares its decoder with MPEG-2.

[See the counting method and H.265 measurements](../bench/overview/README.md#decoder-complexity-and-bitrate). H.265 is included in the bitrate comparison only. The timing results below cover the other codecs.

## Software decoding

On one worker, **Pata averaged 3.33 ms per frame** across both resolutions, compared with 3.74 ms for H.264 and 3.68 ms for VP9. It also used less memory than either decoder. MPEG-1 decoded fastest, while VP9 made the smallest files.

Switch metrics to compare [actual encodes](../bench/overview/summary.csv) at similar average PSNR, or [compare 720p and 1080p](performance.md#decode-time) with one or four workers.

<!-- comparison -->

Each decoder ran six warm passes on a Ryzen 7 5700U under Linux. FFmpeg timings include Python call overhead. Memory measures the average rise in peak sampled anonymous memory with compressed input already loaded. These timings end at YUV output. The [playback test](performance.md#playback) measures how often the game gets a fresh frame at 60 Hz.

## Rebuild the report

From the repository root, run the following with Python 3.10 or later. It checks the saved measurements and builds a local report without downloading footage.

```sh
python3 bench/overview/report.py
```

Open `bench/runs/overview.html` to filter by clip, resolution, frame rate and worker count. The [benchmark guide](../bench/overview/README.md#measurement-details) lists the encoder settings and tools. The [source manifest](../bench/ugc/manifest.csv) includes credits.

## Test the decoder

Use the [CLI](index.md#quick-start) and the bundled demo to check a local decode. Vary `--workers` from 1 to 4 to check the output with different worker counts.

```sh
./pata decode site/assets/flight.pata --workers 2 --rgba -o bench/runs/test.rgba
```

For a full check, follow the [native and browser test instructions](../PLAYBACK.md#reproduce-the-checks). They cover frame order, audio, seeking and playback across group boundaries.
