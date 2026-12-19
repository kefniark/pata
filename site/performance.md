# Performance

Pata decoded 720p video in **0.96 ms per frame** with four workers, using **about a quarter of the memory of H.264**. Even on one worker, it averaged just **2.39 ms per frame**.

## Decode time

Compare software decoders on the same 12 clips per resolution. We measured the wait for each YUV frame on a Ryzen 7 5700U.

<!-- performance -->

**First frame** is the median time to restart a clip already in memory. **Memory** shows how much extra RAM the decoder used at its peak, averaged across clips.

## Where Pata fits

- **Looping backgrounds.** At 720p with four workers, Pata restarted in 2.21 ms, compared with 7.91 ms for H.264 and 9.04 ms for VP9. H.264 and VP9 made smaller files.
- **Games using MPEG video.** MPEG-1 and MPEG-2 decoded faster at 720p. Pata used [22% and 23% fewer bytes](../bench/overview/README.md#compression-at-patas-psnr) respectively at matched YUV PSNR across those 12 clips. It also supports [lossless transparency](quality.md#transparency).
- **Full-screen cutscenes.** With four workers at 1080p, Pata averaged 1.52 ms per frame, ahead of MPEG-1 (1.65 ms), H.264 (1.83 ms) and VP9 (2.05 ms).

The [software test](../bench/overview/README.md#software-decoding-to-yuv) replayed each opaque 30-frame clip six times on Linux. Pata ran in Go. The FFmpeg results include Python call overhead. Each decoder could use fewer workers than requested. Hardware decoding and rendering are outside this test. H.265 appears in the [bitrate comparison](benchmark.md#decoder-complexity) only.

## Choosing a worker count

For 720p, try **one worker** first. All 2,160 deliveries finished within the 16.67 ms interval between updates at 60 Hz. More workers reduce the wait for a frame at the cost of extra CPU time overall.

| Pata | 720p mean | 1080p mean |
|---|---:|---:|
| 1 worker | 2.39 ms | 4.27 ms |
| 2 workers | 1.44 ms | 2.42 ms |
| 4 workers | 0.96 ms | 1.52 ms |

## Playback

For 1080p60, start with **two workers and a two-frame buffer**. The Go player delivered every scheduled picture across 5,108 intervals after startup. Preloading during a scene transition lets the decoder work ahead.

| Workers | Median start | Repeated frames | CPU per frame |
|---:|---:|---:|---:|
| 1 | 25.49 ms | 4 | 8.00 ms |
| **2** | **15.76 ms** | **0** | **8.39 ms** |
| 4 | 10.49 ms | 0 | 9.31 ms |

The [1080p60 playback test](../bench/overview/README.md#two-slot-playback-at-1080p60) ran four passes over 24 opaque clips per worker count. Each tick included a CPU copy to a mock texture and 4 ms of simulated game work. Allow extra time for disk access, audio, GPU upload and display in your game.

## Browser playback

The [WebAssembly player](decoders.md#browser) delivered every scheduled picture at 1080p60 with **one dedicated worker and two presentation slots**. Median startup took 43.52 ms including worker creation and loading Wasm locally. With a single slot, startup took 29.47 ms and the player repeated 62 frames.

The [browser test](../bench/hd/zig/README.md#buffered-wasm-playback-at-1080p60) played the 24 resident clips once each in headless Chromium. Network streaming and actual rendering add costs of their own.

## Memory

At 1920×1080, the Go player adds one padded YUV picture (2.99 MiB) to the usual four-picture decoder. Two optional alpha masks add 3.96 MiB. The [Go memory study](../bench/hd/startup/ownership/README.md) explains how the player shares pictures with the decoder.

The browser copies frames into two reusable slots. Together they use 5.93 MiB for opaque 1080p or 9.89 MiB with alpha, in addition to decoder storage. Budget separately for the compressed movie, audio and textures.
