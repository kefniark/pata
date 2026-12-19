[![Pata パタッ — A small video codec for games.](branding/pata.svg)](site/README.md)

**Pata** is a small, lossy video codec for games. Encode cutscenes and loops at build time.
Play them in **Go, Zig, C, .NET or WebAssembly**.

- **Lightweight, portable decoders** for Pata and Paku fit in under 1,000 lines (video, audio, container).
- **Lossless alpha** lets a shooting star pass behind the trees.
- **[HTTP streaming](PLAYBACK.md#browser)** lets cutscenes start before the download finishes.
- **Seek anywhere** by decoding at most 30 frames.
- **Optional [Paku](https://github.com/kefniark/paku) audio** travels with the video.
- **1080p60** with zero repeated frames in our [two-worker Go test](bench/overview/README.md#two-slot-playback-at-1080p60).

[![A mountain background plus a transparent shooting-star video plus foreground trees form the game scene.](branding/layers.svg)](GUIDE.md#transparency)

**[Run the video demo](site/README.md)** · **[Get started](GUIDE.md)** · [Engine samples](samples/) · [Go API](GUIDE.md#playback-in-go) · [Go decoder guide](decoders/README.md) · [Decoders](site/decoders.md) · [File format](site/specification.md) · [Benchmarks](bench/overview/README.md) · [MIT license](LICENSE)

## Encode a cutscene

With Go 1.27.4 and FFmpeg, run this from the repository root to create `intro.pata`.

```sh
GOEXPERIMENT=simd CGO_ENABLED=0 go run ./cmd/pata encode intro.mp4
```

The same `.pata` file works with all [decoders](site/decoders.md). The format is provisional. Only decode trusted assets.

## Where Pata fits

Across [183 HD clips](bench/hd/review/README.md), Pata used **20% less space**
than MPEG-1 at matched YUV PSNR. In our [720p software test](bench/overview/README.md#where-pata-fits),
it took **17% less time per frame than H.264** and **38% less than VP9** with four workers.

In a [24-clip comparison](bench/overview/README.md#decoder-complexity-and-bitrate),
Pata averaged **5.83 Mb/s** with **89 decoder decisions**.
Left means smaller files. Each step up means 10× as many decisions in code.

[![Pata has 89 decoder decisions, MPEG-1 shares 695 with MPEG-2, VP9 has 2,011, H.265 has 2,731 and H.264 has 3,051.](branding/codec-map.svg)](bench/overview/README.md#decoder-complexity-and-bitrate)
