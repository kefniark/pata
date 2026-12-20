# Decoders

The [Go encoder](index.md#quick-start) writes [PATA v1 video](specification.md).
Go, Zig, C, .NET and WebAssembly all play the same `.pata` file.
[Download the decoders](https://github.com/kefniark/pata/releases) for C/C++, .NET or the browser. The [quick start](../GUIDE.md#quick-start) explains which files to use.

## Go

Import `github.com/kefniark/pata`. From the repository root, verify the build with Go 1.27.4.

```sh
GOEXPERIMENT=simd CGO_ENABLED=0 go test ./...
```

Open the compressed bytes once. Keep them immutable for the lifetime of the player. This example starts at the first frame with two workers.

```go
clip, err := pata.Open(data)
if err != nil {
    return err
}
pictures, err := clip.VideoAt(0, 2)
if err != nil {
    return err
}
defer pictures.Close()
```

On each game tick, call `pictures.Poll(position, show)`. The callback receives the frame index and a borrowed `pata.Frame`. Upload or copy the pixels before returning. Keep drawing the previous texture when the call returns false. Stop on `io.EOF`.

Use elapsed time in [48 kHz ticks](specification.md#timing-and-sound) for silent clips. For sound, create a cursor with `clip.AudioAt(0)` and drive video from the sample reaching the speakers. The [Go playback guide](../PLAYBACK.md#go) covers mixing, pausing and seeking.

## .NET

The [C# bindings](../decoders/csharp/Pata.cs) target .NET Standard 2.1. They call the same Zig library for video, timing and Paku audio through P/Invoke.

Extract [`pata-dotnet.tar.gz`](https://github.com/kefniark/pata/releases) and reference `Pata.dll` in your application. Copy the matching native library from `runtimes/<rid>/native/` beside `Pata.dll` in your output directory. Choose `win`, `linux` or `osx` followed by `-x64` or `-arm64`. Keep both license notices.

```csharp
var clip = Pata.Clip.Open(System.IO.File.ReadAllBytes("intro.pata"));
using var video = clip.At(0);
var rgba = new byte[clip.Width * clip.Height * 4];
while (video.Read(rgba))
{
    // Consume this frame before the next read reuses the buffer.
}
```

Keep the input bytes unchanged. Use `video.Seek(frame)` to jump or loop. For direct access to YUV420 and optional alpha, use `video.Read(out Pata.Frame frame)`. The planes are borrowed until the next read, seek or disposal.

If `clip.HasAudio` is true, `clip.AudioAt(0)` opens a 48 kHz stereo cursor. Its `Read(shortBuffer)` returns the number of interleaved PCM16 values. Decode ahead of the mixer and use `clip.FrameAt(sample)` with the audible stereo pair position.

## Zig and C

Extract [`pata-c.tar.gz`](https://github.com/kefniark/pata/releases), add `include/` to your header search path and link the library for your target. For example, on Linux x64, run `cc game.c -Iinclude lib/linux-x64/libpata.a -o game`. This library includes both Pata video and Paku audio.

Read the index with [movie.h](../decoders/zig/movie.h) and pass a complete group to [pata_open](../decoders/zig/pata.h). Call `pata_next` once per picture, then read the planes with `pata_plane` before advancing.

See the [native example](../bench/hd/zig/movie.c) for storage, audio and seek handling.

Browse the [Pata source](../decoders/zig/) and [Paku source](https://github.com/kefniark/paku/blob/13242fd70e32e0a80ea8841bfaec260a30919c3f/decoders/zig/paku.zig) on GitHub.

## Browser

Extract [`pata-web.tar.gz`](https://github.com/kefniark/pata/releases). Serve the [JavaScript modules and Wasm files](../decoders/zig/README.md#build) from the same directory, including both license notices. For a silent movie, pass `null` for the audio context. Supply your own synchronous `uploadPlanes` function to draw each frame.

```js
import { Movie } from './movie.js'

const audio = new AudioContext()
const clip = await Movie.open(audio, await fetch('./flight.pata'), { loop: true })

// Call from a Play button so the browser can enable sound.
async function play() {
  await clip.play()
  tick()
}

function tick() {
  clip.poll(uploadPlanes)
  requestAnimationFrame(tick)
}
```

The callback receives `width`, `height`, `index`, and the borrowed planes `y`, `u`, `v` and `a`. The alpha plane is null for opaque groups. The [demo source](assets/demo.js) shows how to convert the planes for a canvas.

With `loop: true`, the player queues the beginning of the next pass before the current one finishes. Omit this option for one-shot playback and stop polling when `clip.ended` is true. Call `clip.pause()` to freeze playback. Await `clip.seek(position)` before resuming with `clip.play()`. Always call `clip.close()` when leaving the scene.

The [browser player](../decoders/zig/README.md#browser-playback) uses a dedicated worker and two presentation slots. Multiple workers require cross-origin isolation. See [performance](performance.md#browser-playback) for startup costs.
