# A small video codec for **games.**

Encode cutscenes, looping backgrounds and transparent effects at build time. Play them back in Go, Zig, C, .NET or the browser with optional [Paku](https://kefniark.github.io/paku/) audio.

[Get started](#quick-start) [View benchmark](benchmark.md)

---

- [**20% smaller** than MPEG-1 across 183 clips](benchmark.md#file-size)
- [**1080p60** in the Go playback test](performance.md#playback)
- [**Lossless alpha** for layered game scenes](quality.md#transparency)

---

## Quick start

[Download the Pata CLI](https://github.com/kefniark/pata/releases) for Linux, macOS or Windows. Choose `x64` for Intel or AMD and `arm64` for Apple silicon or other 64-bit Arm devices.

Extract `pata-cli-<os>-<arch>.tar.gz` and add the folder containing `pata` (`pata.exe` on Windows) to your PATH. Run `pata --help` to check the installation.

### Encode a cutscene

For MP4 input, put FFmpeg on your PATH and run this command beside your video. Use a source with a width divisible by 16 and an even height, up to 1920×1088.

```sh
pata encode intro.mp4
```

Pata writes `intro.pata` next to the source. It includes the first audio track when available. Add `--no-audio` for a silent loop, or `--audio` to require sound.

### Try the demo offline

Pata runs in a ten-second loop to an original [Paku](https://kefniark.github.io/paku/) soundtrack. Use the speaker to mute the music or the checkerboard to see the alpha channel. Download [flight.pata](assets/flight.pata) and run these commands in the download folder to inspect the frames with FFplay.

```sh
pata decode flight.pata --rgba -o flight.rgba
ffplay -f rawvideo -pixel_format rgba -video_size 640x400 -framerate 24 flight.rgba
```

### Add a transparent effect

Export straight RGBA with eight bits per channel. This example uses a tightly packed raw file at 30 fps. Pata compresses color with some loss and preserves [every alpha value](quality.md#transparency).

```sh
pata encode sparks.rgba --size 1280x720 --fps 30
```

See the [CLI guide](../GUIDE.md#command-line) for batch encoding, Y4M input and custom FFmpeg filters.

## How Pata works

The encoder splits a movie into [independent groups](specification.md#seek-index) of up to 30 frames. To seek, the player jumps to the group containing the target frame and decodes forward from there.

With **HTTP streaming**, the [browser player](decoders.md#browser) can start a cutscene while the rest of the movie downloads. If the server supports [byte ranges](../PLAYBACK.md#browser), you can also jump ahead without downloading the frames in between.

The decoder reuses up to four pictures for prediction. A [buffered player](performance.md) can prepare the next frame while the game draws the current one. The memory needed for decoded pictures stays the same as a clip gets longer.

The Pata video decoder, Paku audio decoder and movie reader fit in under 1,000 lines of Zig, excluding generated lookup tables. You can copy the code into your game or port it to another language.

Pata is experimental. Keep your source files so you can re-encode them when the format changes. Only decode trusted assets.

## Open source and patents

Pata combines established video techniques. Motion compensation reuses parts of nearby frames, an 8×8 transform represents the differences, and rANS packs the result into fewer bits.

Pata is [MIT licensed](https://github.com/kefniark/pata/blob/main/LICENSE). You can modify the decoder and ship it in commercial games without paying royalties to the project. Keep the copyright and license notices with your copy. The MIT license doesn’t cover third-party patent rights.
