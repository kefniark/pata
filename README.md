[![Pata パタッ — A small video codec for games.](branding/pata.svg)](https://kefniark.github.io/pata/)

**Pata** is a small, lossy video codec for games. Use it for cutscenes,
looping backgrounds and transparent sprites.

- **Lossless alpha** lets a shooting star pass behind the trees.
- **[HTTP streaming](PLAYBACK.md#browser)** lets cutscenes start before the download finishes.
- **Seek anywhere** by decoding at most 30 frames.
- **Optional [Paku](https://github.com/kefniark/paku) audio** travels with the video.
- **1080p60** with zero repeated frames in our [two-worker Go test](bench/overview/README.md#two-slot-playback-at-1080p60).

[![A mountain background plus a transparent shooting-star video plus foreground trees form the game scene.](branding/layers.svg)](GUIDE.md#transparency)

**[Download the Pata CLI](https://github.com/kefniark/pata/releases)** · **[Run the video demo](https://kefniark.github.io/pata/)** · **[Get started](GUIDE.md)**

[Engine samples](samples/) · [Go API](GUIDE.md#playback-in-go) · [Go decoder guide](decoders/README.md) · [Decoders](site/decoders.md) · [File format](site/specification.md) · [Benchmarks](bench/overview/README.md) · [MIT license](LICENSE)

## Why games?

A game has to keep drawing the scene and responding to input while video
plays. Pata gives the engine control over when to show each frame. If the
next frame is still decoding, the game can draw the previous one and keep
running.

- **Simple decoder.** The [Zig implementation](decoders/zig/README.md) fits
  video, Paku audio and file reading into fewer than 1,000 lines.
- **One asset across platforms.** The same `.pata` file plays in Go, Zig,
  C, .NET and WebAssembly. Our [Ebitengine and PixiJS samples](samples/)
  use the same animated runner and soundtrack.
- **Predictable memory use.** The decoder reuses a handful of frame buffers.
  A longer cutscene needs no extra memory for decoded frames at the same
  resolution.
- **Control over CPU use.** The Go decoder can run on one worker or split
  the work across up to four to get frames ready sooner.

## Where Pata fits

Across [183 HD clips](bench/hd/review/README.md), Pata used **20% less space**
than MPEG-1 at matched YUV PSNR. In our [720p software test](bench/overview/README.md#where-pata-fits),
it took **17% less time per frame than H.264** and **38% less than VP9** with four workers.

In a [24-clip comparison](bench/overview/README.md#decoder-complexity-and-bitrate),
Pata averaged **5.83 Mb/s** with **89 decoder decisions**.
Left means smaller files. Each step up means 10× as many decisions in code.

[![Pata has 89 decoder decisions, MPEG-1 shares 695 with MPEG-2, VP9 has 2,011, H.265 has 2,731 and H.264 has 3,051.](branding/codec-map.svg)](bench/overview/README.md#decoder-complexity-and-bitrate)
