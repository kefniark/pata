# Zig decoder for PATA v1

Use the [Go encoder](../../GUIDE.md#quick-start) to prepare PATA v1 clips. The [native C ABI](pata.h) is synchronous. The [browser player](web/player.js) uses the same decoder in a dedicated Worker and queues two display frames by default.

Use [Movie](../../PLAYBACK.md#browser) for timed `.pata` playback and seeking with or without Paku audio. Native applications use [movie.h](movie.h) to locate groups before passing them to [pata.h](pata.h).

## Build

From the repository root with Zig 0.17.1, Python 3 and the Go SIMD toolchain, run

```sh
sh decoders/zig/build.sh
GOEXPERIMENT=simd CGO_ENABLED=0 go build ./cmd/pata
./pata encode scene.mp4 -o scene.pata
```

The build writes native libraries, headers, browser modules and Wasm binaries under `bench/runs/zig/`. Serve `movie.js`, `file.js`, `movie.wasm`, `player.js`, `decode.js`, `decoder.js`, `band.js`, `pata.wasm` and `shared.wasm` together. Use a JavaScript MIME type for the modules and `application/wasm` for Wasm.

## Browser playback

For automatic timing, use `await Movie.open(audioContext, "/movies/scene.pata")`
from `movie.js`. See [play, pause and seek](../../PLAYBACK.md#browser).
For a small demo, pass a fresh fetch `Response` to `Movie.open` to start
decoding as the file arrives and keep the data in memory for seeking. Use a
URL for larger movies so the player can request ranges instead.

The lower-level example below consumes only the video track and leaves
the clock to the game.

```js
import { Player } from "./player.js";

const player = new Player("/movies/scene.pata");
await player.ready; // Start the media clock here.

// Call once when a new video frame is due.
function videoTick() {
  if (player.ended) return;
  const advanced = player.poll(({ width, height, y, u, v, a }) => {
    uploadPlanes(width, height, y, u, v, a);
  });
  if (advanced) advanceVideoClock();
  // Otherwise keep drawing the previous texture.
}

// Call player.close() on teardown, including early exits.
```

- Supply a URL or a resident `ArrayBuffer`. A resident buffer transfers ownership to the Worker. Pass `bytes.slice(0)` if you need to keep your own copy. URL input uses a single streaming Fetch request. The Worker validates the 16-byte header through Zig’s `pata_group_size` and assembles one complete compressed group directly in Wasm memory. A group may straddle any number of HTTP chunks. The browser adapter limits each compressed group to 32 MiB.
- `ready` resolves once two pictures are queued or a one-picture clip ends. The player never waits for a second frame from an already finished clip. When the first group has just one picture in a longer clip, startup needs the next group. Keep frame rate, media clock and audio in the game.
- `poll(use)` calls a synchronous function at most once. It returns true for one delivery and false if nothing is ready. Use `ended` to distinguish EOF. Empty polls keep the same picture due. No frames are skipped. `bufferedFrames` counts frames queued on the game thread.
- The callback receives `index` in display order across groups, visible dimensions and tightly packed `Uint8Array` planes. Y and optional A have full resolution. U and V have half width and height. Opaque frames have `a === null`. Upload or copy before returning. The worker reuses the buffers immediately. Avoid retaining views or using an async callback.
- Handle startup failures from `ready` and later errors thrown by `poll` after queued frames drain. `close()` stops fetching and decoding, discards pending pictures and is safe to repeat. Closing before startup rejects `ready` with `AbortError`.
- `new Player(source, { workers: 2, buffered: true })` shows the defaults. One to four workers include the coordinator. The shared build needs [cross-origin isolation](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/SharedArrayBuffer#security_requirements). Without it, the player uses the single-worker SIMD build. Check `player.workers` for the effective count. The [test server](../../bench/hd/zig/browser.cjs) demonstrates isolation headers. `buffered: false` delivers the first frame sooner and waits for its release before decoding another.

### Buffer ownership

The decoder can reuse its planes on every call. To keep queued pictures stable, the coordinator copies visible planes into a free presentation slot, then transfers that slot to the game thread. A successful poll returns the slot to the Worker, including when the upload function throws. With both slots in use the Worker may finish decoding one more picture in the existing decoder storage, then waits for a slot. This bounds the decoded queue even if the game pauses.

Each 1920×1080 slot costs 3,110,400 bytes for YUV420 or 5,184,000 bytes with alpha. Two slots use 5.93 MiB or 9.89 MiB respectively. Slots grow to their largest picture. These figures exclude the decoder, compressed input, browser network buffers and GPU textures. The game thread never waits on an atomic operation.

See [native and web benchmarks](../../bench/hd/zig/README.md) for conformance, reproduction and 60 Hz playback measurements.
