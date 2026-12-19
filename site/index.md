# A small video codec for **games.**

Encode cutscenes, looping backgrounds and transparent effects at build time. Play them back in Go, Zig, C, .NET or the browser with optional [Paku](https://kefniark.github.io/paku/) audio.

[Get started](#quick-start) [View benchmark](benchmark.md)

---

- [**20% smaller** than MPEG-1 across 183 clips](benchmark.md#file-size)
- [**1080p60** in the Go playback test](performance.md#playback)
- [**Lossless alpha** for layered game scenes](quality.md#transparency)

---

## Quick start

[Download the CLI](https://github.com/kefniark/pata/releases) for Linux, macOS or Windows and extract it. Choose `x64` for Intel or AMD and `arm64` for Apple silicon or other 64-bit Arm devices.

To build from source, run these commands in the [Pata repository](https://github.com/kefniark/pata) with Go 1.27.4.

```sh
export GOEXPERIMENT=simd CGO_ENABLED=0
go build ./cmd/pata
```

### Encode a cutscene

Put FFmpeg on your PATH, then run this command from the folder containing the CLI. Use a source with a width divisible by 16 and an even height, up to 1920×1088.

```sh
./pata encode intro.mp4
```

Pata writes `intro.pata` next to the source. It includes the first audio track when available. Add `--no-audio` for a silent loop, or `--audio` to require sound.

### Try the demo offline

Pata runs in a ten-second loop to an original [Paku](https://kefniark.github.io/paku/) soundtrack. Use the speaker to mute the music or the checkerboard to see the alpha channel. To inspect the decoded frames, use the bundled clip and FFplay.

```sh
./pata decode site/assets/flight.pata --rgba -o bench/runs/flight.rgba
ffplay -f rawvideo -pixel_format rgba -video_size 640x400 -framerate 24 bench/runs/flight.rgba
```

### Add a transparent effect

Export straight RGBA with eight bits per channel. This example uses a tightly packed raw file at 30 fps. Pata compresses color with some loss and preserves [every alpha value](quality.md#transparency).

```sh
./pata encode sparks.rgba --size 1280x720 --fps 30
```

See the [CLI guide](../GUIDE.md#command-line) for batch encoding, Y4M input and custom FFmpeg filters.

## How Pata works

The encoder splits a movie into [independent groups](specification.md#seek-index) of up to 30 frames. To seek, the player jumps to the group containing the target frame and decodes forward from there.

With **HTTP streaming**, the [browser player](decoders.md#browser) can start a cutscene while the rest of the movie downloads. If the server supports [byte ranges](../PLAYBACK.md#browser), you can also jump ahead without downloading the frames in between.

The decoder reuses up to four pictures for prediction. A [buffered player](performance.md) can prepare the next frame while the game draws the current one. The memory needed for decoded pictures stays the same as a clip gets longer.

The Pata video decoder, Paku audio decoder and movie reader fit in under 1,000 lines of Zig, excluding generated lookup tables. You can copy the code into your game or port it to another language.

Pata is experimental. Keep your source files so you can re-encode them when the format changes. Only decode trusted assets.
