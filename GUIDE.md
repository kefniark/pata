# Pata guide

[Overview](README.md) · [Quick start](#quick-start) · [Command line](#command-line) · [Go playback](#playback-in-go) · [Transparency](#transparency) · [Benchmarks](#where-pata-fits) · [Format](#format-status)

Pata uses a single video format, PATA v1. The Go encoder writes indexed
`.pata` files for the Go, Zig, C, .NET and WebAssembly players.

## Quick start

[Download Pata](https://github.com/kefniark/pata/releases) for Linux, macOS or Windows.
Choose `x64` for Intel or AMD and `arm64` for Apple silicon or other 64-bit Arm devices.

| Download | How to use it |
| --- | --- |
| `pata-cli-<os>-<arch>.tar.gz` | Extract the archive and add the folder containing `pata` or `pata.exe` to your PATH. |
| `pata-web.tar.gz` | Serve the JavaScript modules and all three Wasm files together. Import `Movie` from `movie.js` for [browser playback](PLAYBACK.md#browser). |
| `pata.wasm` | Decode raw video groups in your own Wasm host. Distribute `pata.wasm.LICENSE.txt` with the module. |
| `pata-c.tar.gz` | Include `pata.h` and `movie.h`. Link the single static library under `lib/<os>-<arch>/` for video, timing and audio. |
| `pata-dotnet.tar.gz` | Reference `Pata.dll` and copy the library from `runtimes/<rid>/native/` beside it in your application output. |

Run `pata --help` to check the installation. Keep the included license notices with any files you redistribute.

For an export from your video editor, put `ffmpeg` on your PATH and run

```sh
pata encode intro.mp4
```

This writes `intro.pata` beside the original. FFmpeg feeds decoded frames to
Pata, which buffers up to 30 frames at a time. The CLI spools compressed
packets to temporary storage while building the index. It checks that
FFmpeg finished successfully before replacing any output.

Start with the highest-quality export you have. The CLI converts variable
timing to the source’s nominal frame rate. To select a different rate for
a silent clip, [pipe Y4M from FFmpeg](#pipe-from-ffmpeg).

## Command line

```sh
pata encode cutscene.mov -o assets/intro.pata
pata encode videos/ --output assets/
pata encode background.mov --no-audio
pata encode loop.yuv --size 320x180 --fps 60000/1001
pata decode intro.pata -o preview.yuv
pata decode intro.pata --audio -o soundtrack.s16le
```

- **With FFmpeg** the CLI reads MP4, MOV, WebM, MKV, AVI, M4V, MPG, MPEG and MXF.
- **Without FFmpeg** it reads `.y4m` and `.y4m.gz` directly. Use `--size` for raw
  `.yuv` or `.rgba`. Raw YUV uses 8-bit 4:2:0, with Y, U and V planes in that
  order. Both raw formats use tightly packed rows and default to 30 fps.
  Y4M supplies its own rate. These inputs create silent files.
- **Audio** is automatic for media files. Encode with `--no-audio` to omit it,
  or `--audio` to require it. Decode with `--audio` for stereo PCM16LE at 48 kHz.
- **Directories** are scanned recursively and keep their folder structure.
  With `--size`, the CLI selects `.yuv` and `.rgba` files. Use `--force` to replace
  existing outputs. Run `pata --help` for all options.

### Pipe from FFmpeg

Use a pipe for custom filters or other input formats. Y4M carries the
dimensions through the pipe. Pata can start encoding before the clip ends. Use progressive frames with a width divisible by 16 and
an even height, up to 1920×1088.

```sh
ffmpeg -i scene.mp4 -pix_fmt yuv420p -f yuv4mpegpipe - | pata encode - -o scene.pata
```

For example, to turn a 16:9 capture into a 720p clip at 30 fps, run

```sh
ffmpeg -i capture.mov -vf "scale=1280:720,fps=30" -pix_fmt yuv420p -f yuv4mpegpipe - | pata encode - -o capture.pata
```

With stdin and no `-o`, Pata writes the indexed file to stdout after EOF. In Bash
scripts, use `set -o pipefail` to catch FFmpeg errors. A pipe that ends
between frames can leave a shorter, valid clip. Direct file input lets
Pata detect that failure before publishing the file.

### Try the bundled clip offline

Run these commands from the repository root. The [sample videos](bench/README.md#media-attribution) have their own licenses. Keep each clip’s [notice](bench/notices/) and the description of changes with redistributed copies.

```sh
pata encode bench/samples/Johnny_1280x720_60.y4m.gz -o intro.pata
pata decode intro.pata --workers 4 -o preview.yuv
```

To watch the 48-frame sample with FFplay, supply the dimensions and
frame rate because raw YUV has no header.

```sh
ffplay -f rawvideo -pixel_format yuv420p -video_size 320x180 -framerate 60 preview.yuv
```

## Playback in Go

For Go development and the benchmarks, use Go 1.27.4 with these settings.

```sh
export GOEXPERIMENT=simd CGO_ENABLED=0
```

Import `github.com/kefniark/pata` for the Go codec, indexed files and playback.
The Go module uses [Paku](https://github.com/kefniark/paku) for soundtrack support.

| Task | Entry point |
| --- | --- |
| Play a clip with seeking or synchronized audio | [`pata.Open(data)`](PLAYBACK.md#go) |
| Poll video frames from the game loop | [`pata.NewPlayer(data, workers)`](player.go) or `pata.NewBufferedPlayer(data, workers)` |
| Read a file sequentially | [`pata.NewReader(src)`](file.go), then `Next()` for each video group and its optional audio packet |
| Decode one group synchronously | [`pata.New(workers)`](decoder.go), then `DecodeGroup` |

See the [Go decoder guide](decoders/README.md) for frame lifetimes, error handling and how the decoder works.

An opened clip exposes `Rate()`, `Frames()`, `HasAudio()` and a common 48 kHz timeline.
Use `VideoAt` and, when sound is present, `AudioAt` to start both tracks
at the same position. With silent clips use elapsed game time.

To write a file, pass a [`pata.Muxer`](file.go) to `pata.Encode` or `pata.EncodeRGBA`
and call `Finish`. A 61-frame file contains groups of 30, 30 and 1.
See the [CLI decoder](cmd/pata/decode.go) for a streaming example.

### Polling on the game thread

For video alone, create a player once with `player, err := pata.NewPlayer(clip, 4)`
and check the returned error. The player reads the video track of an in-memory
`.pata` file in the background. Keep the clip immutable until you call
`player.Close()` at teardown. Close waits for decoding in progress.

When a frame is due, poll once on the game thread. The callback runs on that
thread. Copy or upload the borrowed planes before returning.

```go
ready, err := player.Poll(upload) // upload has type func(pata.Frame)
if err == io.EOF {
    return endPlayback()
}
if err != nil {
    return err
}
if ready {
    advanceVideoClock()
}
// Keep drawing the previous texture when the next frame is late.
```

`pata.NewPlayer` holds one borrowed frame without making another pixel buffer.
For smoother [1080p playback across group boundaries](bench/hd/startup/README.md),
use `pata.NewBufferedPlayer(clip, 2)` during loading. It waits for two decoded
frames or the end of the clip before presenting the first frame. The decoder hands YUV directly to the player.
For ordinary 1920×1080 groups of four or more pictures, the fifth padded
picture adds 2.99 MiB to the synchronous decoder. Very short clips still
reserve five pictures. Two alpha masks add another 3.96 MiB for transparent
video. Start the media clock on the first successful poll. Both players deliver frames in order.
Repeats can put video behind audio. For 60 Hz playback, poll at the start of
the render tick so the game can prepare the frame for the next refresh.
The [current benchmark](bench/overview/README.md) separates buffered 1080p60
playback from synchronous decoder timings. See the [direct YUV handoff
study](bench/hd/startup/ownership/README.md) for memory and startup costs.
The [10 ms pacing study](bench/hd/pacing/README.md) measures the time between decoded frames.

## Transparency

Export **straight RGBA** with 8 bits per channel. Pata preserves every alpha
value it receives. Color stays lossy. The RGBA encoder uses limited-range
BT.601 and weights each 2×2 chroma sample by opacity so the RGB under a
fully transparent pixel cannot tint its neighbors.

```sh
pata encode sparks.mov
pata encode glow.rgba --size 1280x720
pata decode glow.pata --rgba -o preview.rgba
ffmpeg -i glow.mov -pix_fmt rgba -f rawvideo - | pata encode - --rgba --size 1280x720 -o effect.pata
```

For direct imports, the CLI detects alpha exposed by FFmpeg and reopens
the source as packed RGBA. Tagged VP8 and VP9 alpha tracks in WebM or
MKV need an FFmpeg build with libvpx. For precise control over the input,
supply raw RGBA. Default YUV output discards transparency. Use `--rgba`
for straight RGBA output. Fully transparent pixels export as transparent black.

In Go, use `pata.EncodeRGBA(dst, src, width, height)` or
`pata.EncodeGroupRGBA(pixels, width, height)`. Each group that contains
transparency has a full-resolution, one-byte-per-pixel `Frame.A`. An opaque
group has no mask payload and returns a nil `A`. The decoder reuses a
single mask. Read or copy it before the callback returns. Its buffer persists
between groups, about 0.88 MiB at 720p or 1.98 MiB at 1080p.

For Ebitengine, prepare one reusable `4*width*height` byte buffer per
queued frame. In the decode callback, fill a free buffer before handing
it to your playback queue.

```go
if err := frame.PremultipliedRGBA(pixels); err != nil {
    return err
}
```

When that frame is due, upload it with
[`WritePixels`](https://pkg.go.dev/github.com/hajimehoshi/ebiten/v2#Image.WritePixels)
to an image of the same dimensions. Draw the video after the background
and before foreground elements. Reuse the image on ticks without a new frame.

```go
layer.WritePixels(pixels)
screen.DrawImage(layer, nil)
```

Use `frame.StraightRGBA(pixels)` for export. Both helpers assume limited-range
BT.601. For YUV sources using other color matrices, use the borrowed planes
and your own conversion. See [transparency measurements](bench/alpha.md)
for the separate costs of mask decoding and RGBA conversion.

## Where Pata fits

The [24-clip software benchmark](bench/overview/README.md#software-decoding-to-yuv)
compares actual file sizes and single-worker decode times on a Ryzen 7 5700U.
See the [codec map](bench/overview/README.md#decoder-complexity-and-bitrate)
for estimated bitrates at matched PSNR and source complexity.

[![Pata used 17.49 MB and averaged 3.33 ms per frame in the 24-clip test.](branding/codec-comparison.svg)](bench/overview/summary.csv)

On [183 review windows](bench/hd/review/README.md), Pata saved **20.43%** in aggregate
and **29.77%** at the median against MPEG-1 at matched YUV PSNR.
See the [source audit](bench/ugc/README.md) for selection criteria and the
[playback measurements](bench/hd/README.md#playback-cpu-and-memory) for separate CPU and memory results.

To run the [offline benchmark](bench/README.md#run) on the 23 bundled samples, use

```sh
go test ./...
go run ./bench > results.csv
go run ./bench/cmd/complexity
```

## Repository layout

| Path | Purpose |
| --- | --- |
| Module root | The Go package includes [encoding](encoder.go), [group decoding](decoder.go), [file reading and muxing](file.go), [playback and audio sync](player.go) and [RGBA conversion](rgba.go). |
| [cmd/pata](cmd/pata/) | Command-line encoder and decoder |
| [decoders](decoders/) | The [Zig port](decoders/zig/README.md), C interface, [.NET bindings](site/decoders.md#net), WebAssembly player and the 12 KiB entropy table shared with Go |
| [bench](bench/README.md) | Samples, commands, measurements and [archived studies](bench/archive/README.md) |
| [site](site/README.md) and [branding](branding/) | Website and artwork |

Run `mise run release` to build all downloads and `SHA256SUMS` in `dist/`.
The [release workflow](.github/workflows/release.yml) tests the packages and attaches them when you publish a GitHub release. A manual run keeps the downloads in GitHub Actions.

## Format status

The format is **provisional**. Decode trusted assets only.
The [file header and index](PLAYBACK.md#pata-binary-layout) precede the
video groups and optional audio. Each [PATA v1 group](site/specification.md#video-groups)
has a 16-byte header. Byte 7 stores the explicit frame count (1–31).
The file encoder writes groups of 30 frames and a final group of 1–30.

Bit 7 of header byte 6 signals an alpha stream after the last color band.
The low six bits hold the quantizer. Bit 6 is reserved. Alpha starts at
zero for each independent group and updates in display order. Each mask
covers exactly width × height samples, with no padding.

- Opcodes 0 and 1 skip or fill a positive little-endian uint16 count of
  32-pixel spans. Fill takes one more byte for the value.
- Opcode 2 expands a 32-bit little-endian mask to 0 or 255, low bit first.
  Opcode 3 copies 32 literal samples.
- Opcodes 4 through 10 carry a seed followed by 32 zigzag-coded differences
  modulo 256, packed low bits first using opcode minus 3 bits per sample.
- Opcodes 32 through 63 fill 1 through 32 samples with the following byte.

The 112 five-bit selectors occupy 70 bytes. They select among 32 distributions
in a shared 12 KiB table. Up to four horizontal bands have independent entropy
state. The decoder supports half-pixel motion, bidirectional prediction and
8×8 inverse transforms. The [complexity tool](bench/cmd/complexity/main.go) counts
89 decisions across four decoder files, including workers and alpha.
The optional output conversion methods in [rgba.go](rgba.go) add 15 more. Input conversion belongs to the encoder.
