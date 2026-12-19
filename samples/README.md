# Pata + Paku in a game loop

Both samples draw the same [ten-second movie](../site/assets/flight.pata) over a scrolling rooftop. The runner is a transparent video sprite. The engine draws the skyline and track, and the Paku soundtrack sets the pace.

Run these commands from the repository root with [mise](https://mise.jdx.dev/) installed.

| Engine | Install tools once | Run |
| --- | --- | --- |
| [Ebitengine](ebiten/main.go) · pure Go | `mise install go` | `mise run sample:ebiten` |
| [PixiJS](pixijs/main.js) · WebAssembly | `mise install go zig python node` | `mise run sample:pixijs` |

Open [the PixiJS sample](http://127.0.0.1:8081/) and press **Play** to enable browser audio. Ebitengine starts automatically. Click the scene or press **Space** to pause and resume. Press **M** to mute or unmute. **Esc** exits Ebitengine.

## Ebitengine

[main.go](ebiten/main.go) uses a separate Go module with a local replacement for Pata. The repository sets `CGO_ENABLED=0` and `GOEXPERIMENT=simd`.

- For this short loop, `AudioAt` decodes the soundtrack once into stereo PCM16. Ebitengine loops it at 48 kHz.
- `Update` converts the audio player's position to sample pairs and calls `Video.Poll`. Each time the audio wraps, a fresh video cursor starts at the matching sample.
- `Frame.PremultipliedRGBA` fills a reusable buffer for `Image.WritePixels`. Between video frames, `Draw` keeps using the previous texture.

## PixiJS

[main.js](pixijs/main.js) opens a fetch response with `Movie.open` and polls it on the PixiJS ticker. The Wasm player handles video decoding in a worker and schedules Paku audio through Web Audio.

[sprite.js](pixijs/sprite.js) converts the borrowed YUV420 and alpha planes into one premultiplied RGBA texture. Call `source.update()` before the callback returns so the worker can reuse its buffers.

Run `mise run sample:pixijs:build` to generate the standalone static files under `samples/pixijs/dist/`. Serve the directory over HTTP with the `.wasm` MIME type `application/wasm`. The build includes PixiJS, the player, the movie, the scenery and license notices.

## Performance at higher resolutions

Both samples convert YUV420 to RGBA on the CPU only when a new video frame arrives. That works well for the runner. At 1080p, the CPU has 2.25 times as many pixels to process as at 720p, even if you draw the sprite at the same size.

| Video | Ebitengine (Go) | PixiJS (JavaScript) |
| --- | ---: | ---: |
| 640×400 transparent runner | 0.9 ms | 1.4 ms |
| 720p opaque | 5.1 ms | 6.1–7.8 ms |
| 1080p opaque | 10.6 ms | 14.2–16.9 ms |

These are median CPU times for conversion and texture submission per new video frame on a Ryzen 7 5700U with software rendering. They exclude decoding and GPU completion. Ranges span two browser runs.

At **60 FPS**, the whole game has **16.7 ms per frame**. Even with a slower video frame rate, a single 1080p conversion can leave little time for gameplay on that tick.

If profiling shows conversion is the bottleneck, try a lower source resolution or **move YUV conversion to a shader**. Upload the Y, U, V and optional alpha planes, then convert to RGB and premultiply by alpha when drawing.

- **Ebitengine** — Pack the plane bytes into RGBA images and unpack them in a Kage shader in place of `Frame.PremultipliedRGBA`.
- **PixiJS** — Use single-channel textures and a fragment shader in place of `writePixels` in [sprite.js](pixijs/sprite.js). The Wasm worker already handles decoding.
