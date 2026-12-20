# Pata movies with Paku audio

Every `.pata` file has a frame rate, indexed video groups and an optional
Paku soundtrack. The CLI includes the first audio track automatically.
Silent files store zero audio bytes in every entry. This is an experimental
format for trusted game assets.

## Encode with the CLI

[Download the prebuilt CLI](GUIDE.md#quick-start) and put `pata` and FFmpeg on your PATH.
Encode once for Go, Zig, C, [.NET](site/decoders.md#net) and WebAssembly.

```sh
pata encode intro.mp4
pata encode background.mp4 --no-audio
pata decode intro.pata -o preview.yuv
pata decode intro.pata --audio -o preview.s16le
```

FFmpeg selects the first moving video and first audio track. Use
`--no-audio` to omit sound or `--audio` to fail if the track is missing.
Raw YUV and RGBA default to 30 fps. Set `--fps 60` or `--fps 30000/1001`
with `--size` for a different rate. Y4M supplies its own rate, with a
30 fps fallback for unknown timing. The movie path converts variable timing to the
source's nominal constant rate with `fps=source_fps:start_time=0`. Verify
that rate for variable-rate captures. FFmpeg aligns and resamples the
soundtrack from the same zero with `aresample=48000:async=1:first_pts=0`.
Audio is stereo at 48 kHz. Late audio starts with silence. The encoder
pads short tracks before lossy compression and trims long ones to video
duration. A temporary file holds the compressed body until the front index
is ready, including for stdout. The Go CLI reads the index and one compressed group at a time
to extract either track. Use `--rgba` for video extraction with transparency.

## One playback clock

A sample position counts stereo pairs, starting at zero. Frame `f` starts
at `round(f × 48000 × fpsDen / fpsNum)`, with ties rounded up. Subtract
successive absolute boundaries for packet lengths. At 30000/1001 fps, a
30-frame segment occupies 48048 pairs. A final five frames add 8008 pairs.

Use the position reaching the speakers. Subtract buffered or device latency
from a mixer write cursor, and convert device frames to 48 kHz positions
if resampling. Hold the previous texture until a new frame is due. A late
frame can be omitted from presentation while the video decoder still
reconstructs it for references. An audio underrun must freeze the media
position during any silence inserted by the player.

## Browser

Extract [`pata-web.tar.gz`](https://github.com/kefniark/pata/releases) and serve the
JavaScript modules and Wasm files from one directory. Include both MIT
license notices. Use a browser with
transferable readable streams and Web Audio. The player also accepts an
immutable resident `ArrayBuffer`. For short clips like the demo,
`Movie.open(audio, await fetch("flight.pata"), { loop: true })` can start decoding the
first group while the rest downloads. The response stays in memory for
seeks and replay. The optional `loop` setting schedules the next pass ahead
of time without restarting the decoder. The sample position and frame
index wrap to zero. A single-use `ReadableStream` cannot loop. Use a URL
for larger movies.

With a URL, the player consumes one sequential
response and requests the indexed byte range on seeks. If the server
responds with a complete file it discards the prefix. Serve uncompressed
bytes. For cross-origin range requests expose `Content-Range` through CORS.

```js
import { Movie } from "./movie.js";

const audio = new AudioContext();
const clip = await Movie.open(audio, "/movies/intro.pata", { workers: 2 });
// In a user gesture handler
await clip.play();

// Each game render tick, including while audio is buffering
clip.poll(({ index, width, height, y, u, v, a }) => {
  uploadPlanes(width, height, y, u, v, a);
});

// Example control handlers
clip.pause();
await clip.seek(Math.floor(clip.samples / 2)); // completes paused
await clip.play();
// On teardown
clip.close();
```

For a silent asset, `Movie.open(null, url)` works without Web Audio. When
`clip.hasAudio` is false the player uses `performance.now()` and still
expresses time in 48 kHz ticks. Passing an audio context works for both.

`poll` borrows the same plane views as the raw player. Copy or upload them
synchronously. It returns false when the previous texture should stay up.
Check `ended` after polling. `position` and `samples` count stereo pairs.
Await control operations before issuing the next one. Supply an optional
`destination` AudioNode to use the game mixer.

The worker holds two presentation frames and accepts groups up to 32 MiB.
When audio is present, the game thread decodes up to three Paku packets into Web Audio
buffers, scheduling against one absolute origin with 50 ms of startup lead.
At 30 fps those buffers hold up to three seconds of stereo float audio
(1.15 MB). Scheduling uses the output timestamp when available. On a
network underrun the player waits at the last scheduled sample and starts
a new schedule when data arrives. Main-thread stalls longer than the queued
audio can also cause a pause. This is a buffered player, with no guarantee
of uninterrupted playback on a specific device.

## Go

Import `github.com/kefniark/pata`. Open once and keep the compressed
bytes immutable. Opening validates the index and opens each Paku packet.
It leaves video decoding to the buffered player. For example, after
checking the result of `pata.Open(data)` and choosing a valid `start` on a clip with audio:

```go
sound, err := clip.AudioAt(start)
if err != nil { return err }
pictures, err := clip.VideoAt(start, 2)
if err != nil { return err }
defer pictures.Close()
```

- Before starting the mixer, poll `pictures.Poll(start, show)` until it
  delivers the first picture. The callback takes `(index int, f pata.Frame)`.
- In the audio callback use `n := sound.Read(dst)`. The return value counts
  interleaved int16 values. Clear `dst[n:]` when the track ends.
- In the game loop call `pictures.Poll(audibleSample, show)`. It returns
  `io.EOF` at the movie duration. Use an absolute position including `start`.
- Give each cursor one owner. Pause both by freezing the mixer and its
  clock. To seek, stop and flush queued sound, close the old video player,
  and create fresh cursors at the same sample. The first poll may need
  several ticks to decode from the preceding group boundary.

With a silent clip, skip `AudioAt`, which returns `pata.ErrNoAudio`.
Use the same `VideoAt` and `Poll` API with a monotonic game clock. Convert
elapsed time to ticks with `start + elapsed.Microseconds()*pata.AudioHz/1_000_000`.
Exclude any paused time and stop at `clip.Samples()`.

To create a file from Go, use an empty seekable scratch file for `Body`.
The optional `PCM` reader supplies stereo PCM16LE at 48 kHz. Leave it nil
for silent video.

```go
m := pata.Muxer{Rate: pata.Rate{Num: 30, Den: 1}, Body: scratch, PCM: pcm}
if err := pata.Encode(&m, yuv, width, height); err != nil { return err }
return m.Finish(output)
```

## Native Zig and C

For [`pata-c.tar.gz`](https://github.com/kefniark/pata/releases), link the single library
under `lib/<os>-<arch>/`. For a [source build](decoders/zig/README.md#build),
link `libpatm.a` with `libpata.a`. The [movie header](decoders/zig/movie.h)
exposes the same functions used by WebAssembly. Read 16 bytes, call
`patm_index_size`, then read and validate that entire prefix with `patm_size`.
Check the returned total against the file size. Retain the prefix.
When `patm_has_audio(index)` is false, drive the clock from elapsed time
at 48,000 ticks per second and skip audio decoding.

For a seek to sample `s` before EOF, find `f = patm_frame(index, s)` and
`i = f / 30`. Read entry `i`. Decode the audio packet using `patm_audio` into
caller-owned scratch ahead of the mixer. Skip `s - patm_sample(index, 30*i)`
stereo pairs. Pass the following video group to `pata_open`, checking the
encoded group length and frame count against the index. Use `pata_next`
through frame `f` and keep advancing to the frame due at each audio tick.
See the [native conformance example](bench/hd/zig/movie.c).

## Pata binary layout

All fields are little-endian. The header is 16 bytes, followed by one
16-byte entry per 30 frames, rounded up. A partial last group is valid.
The index costs 16 bytes per second at 30 fps, plus the 16-byte header.
Independent Paku packets can change audio size and quality relative to a
single Paku file.

| Location | Contents |
| --- | --- |
| Header | `PATM`, fps numerator u32, denominator u32, total frames u32 |
| Entry i | Absolute file offset u64, audio bytes u32, video bytes u32 |
| At entry offset | Optional stereo Paku packet, then one unmodified Pata group |

`PATM` is the file signature. The audio length must be zero for all groups
or nonzero for all groups. Packets are contiguous in playback order. Rates span 1–240 fps, each
rational component at most 1,000,000. The limit is 2²⁰ groups. The first
group's video magic identifies the codec variant. A track uses the same
variant throughout.

## Reproduce the checks

Run both Go suites and run `sh decoders/zig/build.sh` first. The native check
uses a C compiler, Python 3 and FFmpeg with libx264. Set `CHROMIUM` and
`PLAYWRIGHT_CORE` to include headless browser tests, and `NODE` if needed.

```sh
go test ./...
sh bench/hd/zig/check-movie.sh
```

The generated 95-frame 30000/1001 fixture has five flashes and five clicks,
200 ms delayed sound and a short tail. The checks compare decoded PCM and
video, seek across packet boundaries, and simulate a delayed HTTP response
and a blocked rendering thread. They measure media positions in software.
Speaker-to-display latency needs physical device testing.
