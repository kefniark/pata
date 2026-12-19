# Pata decoder benchmarks in Zig

The Go encoder and decoder remain the reference. The [Zig 0.17.1 port](../../../decoders/zig/README.md) decodes PATA v1. A [C ABI](../../../decoders/zig/pata.h) exposes the same operations to native programs and WebAssembly. The only C code is the [Linux test host](pool.c). No allocator, thread runtime or HTTP dependency is embedded in the decoder.

## Measured results

Same 24 opaque **Refine** files as the earlier Go WebAssembly test, 12 per resolution, 30 pictures each. All builds read the same compressed bytes. Each configuration covers 6 warm replays, or 2,160 frame deliveries per resolution. First output includes opening the group. Values are elapsed milliseconds per display picture, with pooled nearest-rank p99. Work can be done ahead of display.

| Runtime | Workers | 720p mean | 720p p99 | 1080p mean | 1080p p99 | 1080p worst | 1080p over 16.67 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Go native | 1 | 2.44 | 12.77 | 4.54 | 26.67 | 36.37 | 66 |
| Zig native | 1 | 1.43 | 7.99 | 2.54 | 19.58 | 22.77 | 48 |
| Zig native | 2 | 0.78 | 4.39 | 1.39 | 10.48 | 14.23 | 0 |
| Zig native | 4 | 0.52 | 3.24 | 0.88 | 6.82 | 9.87 | 0 |
| Go Wasm | 1 | 6.01 | 31.00 | 11.24 | 64.00 | 88.40 | 455 |
| Zig Wasm | 1 | 2.79 | 14.43 | 4.48 | 33.29 | 44.41 | 99 |
| Zig Wasm | 2 | 1.69 | 10.16 | 2.62 | 21.64 | 25.12 | 48 |
| Zig Wasm | 4 | 1.11 | 5.93 | 1.64 | 11.55 | 15.42 | 0 |

The [saved measurements](timings.json.gz) include earlier single-worker Go timings and the new Zig trials. [Results](results.csv) include counts above 10 ms and 30/60 fps budgets. The [manifest](manifest.json) lists the compressed SHA-256, Go display-order YUV SHA-256 and height for each clip. Every native and Wasm configuration checked those hashes before timing. This is the same 24-source pilot as the [codec overview](../../overview/README.md) using the Refine row's files. The current motion encoder uses different bytes.

Linux amd64 on Ryzen 7 5700U, Chromium 156.0.8078.4 headless, Go 1.27.4 with GOEXPERIMENT=simd, Zig ReleaseFast with LLVM. Native Zig uses Python ctypes to call the C ABI and a persistent pthread pool for parallel runs. Wasm uses one dedicated Web Worker or a shared-memory pool of two or four, including the coordinator. Native Go times callbacks inside Go. The two browser harnesses use their respective clock precision. Runs were separate and unpinned. Exact speedup ratios can vary.

All times exclude fetching, copying input into Wasm, worker creation, validation hashes, output transfer, rendering, audio and game logic. They measure synchronous decoding. The worst four-worker browser delivery left about 1.25 ms of a 60 Hz interval. This is a desktop result with no guarantee on mobile. The separate playback run below measures the two-slot player. CPU consumption, thermal behavior and the effect of varying network speed remain unmeasured.

## Buffered Wasm playback at 1080p60

The [browser player](../../../decoders/zig/README.md) defaults to two presentation slots. This test uses the same **24 opaque 1080p clips** as the [Go playback benchmark](../../overview/README.md#two-slot-playback-at-1080p60), with 22 at 1920×1080 and two at 1440×1080. The set includes 1,301 pictures in 51 groups. It differs from the short mixed-resolution Refine comparison above. This run plays each full clip once per configuration, giving 24 starts and **1,277 post-start delivery gaps per row**. The [runner](pace.cjs) checks input hashes and frame order, rotates worker counts and alternates which queue depth runs first.

| Workers | Slots | Start p50 ms | Start worst ms | Gap p99 ms | Gap worst ms | Repeats | Skipped ticks | Tick p99 ms | Tick worst ms | CPU overruns |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 1 | 29.47 | 53.20 | 33.65 | 50.80 | 62 | 0 | 5.19 | 5.35 | 0 |
| 1 | 2 | 43.52 | 97.83 | 17.41 | 17.61 | 0 | 0 | 5.24 | 5.36 | 0 |
| 2 | 1 | 30.48 | 45.09 | 33.02 | 34.24 | 14 | 0 | 5.23 | 5.34 | 0 |
| 2 | 2 | 39.60 | 73.67 | 17.41 | 17.59 | 0 | 0 | 5.23 | 5.50 | 0 |
| 4 | 1 | 31.83 | 41.24 | 17.39 | 34.12 | 1 | 0 | 5.24 | 5.45 | 0 |
| 4 | 2 | 37.66 | 75.62 | 17.38 | 17.59 | 0 | 0 | 5.22 | 5.48 | 0 |

One slot waits for the game to consume a frame before starting the next decode. Two slots prefill both pictures and let the decoder work on a third in its own storage. The extra slot adds 2.97 MiB of visible YUV at 1920×1080. Preload before starting the media clock.

The [recorded ticks](pace.json.gz) and [summary](pace.csv) use desktop Chromium 156.0.8078.4 on the same Linux host. Start runs from player creation with resident compressed input to the end of the first CPU upload. It includes Worker initialization and Wasm loading from loopback. With only 24 starts the nearest-rank p99 equals the maximum. Each tick polls at a fixed 60 Hz schedule, copies available planes into a reusable CPU buffer and simulates 4 ms of game work. A repeat means the poll was empty. Skipped ticks count whole refresh deadlines that elapsed before the game woke. The runner always yields to browser events before polling. A CPU overrun means the tick finished after the next scheduled refresh. Gaps include retries and timer jitter. They measure time between successful CPU copies. Display refresh timing is outside this test. The game has no GPU, audio or real network load in this test.

An [earlier trace](delayed.json.gz) recorded a 611.19 ms gap on `Vlog_1080P-1df9` with one worker and two slots. Tick 58 delivered a picture 595.71 ms after its scheduled time. The earlier harness then caught up in a tight loop, preventing Worker messages from reaching the game thread and registering 46 empty polls. The original pause is unexplained. The table uses a complete rerun of all 24 clips after correcting that clock handling. The older trace stores [delivered, end, finish] per tick. The new trace stores [tick number, wake, delivered, end, finish]. Clock values are microseconds after the first upload.

After building, set NODE, CHROMIUM and PLAYWRIGHT_CORE as for the browser tests. With the [1080p packets](../encoding/README.md) under `bench/runs/packets`, run from the repository root.

```sh
python3 bench/hd/zig/pace.py
(cd bench/runs/zig && "$NODE" ../../hd/zig/pace.cjs ../packets)
python3 bench/hd/zig/pace.py bench/runs/zig/pace.json
```

## Interface

1. Supply a complete group from a file or HTTP response. Use `pata_group_size` on the first 16 bytes to validate the header and read the total size. Apply an application limit before allocating. Keep frame rate in asset metadata.
2. Allocate an aligned context once and reusable pixel storage sized by `pata_pixels`. Open with `pata_open` and keep the compressed bytes alive. The returned count is the number of horizontal bands. Zero means failure.
3. Use `pata_next` once per display frame. Read the planes with `pata_plane` before advancing. Width and height are little-endian uint16 at offsets 8 and 10. Frame count is byte 7. Rows are tightly packed. U and V are half width and half height. Optional alpha is full resolution.
4. For parallel playback, follow [the pool example](pool.c). Each coded picture needs a barrier between bands before any dependent picture. The same shared context works across all lanes. Stop on a failed band or join. The last few display frames may need no band calls.

The port keeps up to four padded YUV pictures and one optional alpha plane. The native caller supplies storage. This API does not extend plane lifetimes across two more display frames as Go's buffered variant does. [SIMD reconstruction](../../../decoders/zig/pixels.zig) uses explicit vectors, strict float32 operations and the reference rounding order. The binary selector bank and initial probabilities come from the Go sources at build time.

Browser hosts can load `pata.wasm` in a single Worker without shared memory. The parallel build `shared.wasm` needs a secure, [cross-origin isolated environment](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/SharedArrayBuffer#security_requirements). See [the adapter](../../../decoders/zig/web/decoder.js) for per-worker stacks and barriers. The original synchronous measurements used a fixed 4 MiB input slot and 32 MiB initial shared memory. The current harness shares the player’s dynamically sized Wasm memory and performs its hash checks outside the timed section.

## Reproduction

Run from the repository root. Generated files go under `bench/runs/zig`. Python 3, Zig 0.17.1 and the existing Go SIMD toolchain are needed. The Linux test host uses a C11 compiler with pthreads. Set CHROMIUM to a browser executable and install playwright-core or set PLAYWRIGHT_CORE to its absolute module directory to run browser tests. NODE defaults to node.

```sh
sh decoders/zig/build.sh
sh bench/hd/zig/check.sh
python3 bench/hd/zig/results.py
```

The self-contained check generates 31 small Go reference groups covering every tail length, varying padded dimensions, YUV and alpha. The native host also tests short inputs and storage. To time the 24 real media excerpts, supply the absolute directory containing the pinned `ID.pata` files from the Refine comparison. Footage is excluded from the repository.

```sh
sh bench/hd/zig/check.sh "$REFINE_PACKETS"
python3 bench/hd/zig/results.py bench/runs/zig/native*.json bench/runs/zig/web*.json
```

The web command serves the selected clips and binaries only on loopback. To cross-compile mobile archives after the build, use the generated source directory.

```sh
cd bench/runs/zig
zig build-lib pata.zig -target aarch64-linux-android -O ReleaseFast -fllvm -fPIC -fstrip -femit-bin=android.a
zig build-lib pata.zig -target aarch64-ios -O ReleaseFast -fllvm -fPIC -fstrip -femit-bin=ios.a
```

Both targets compiled. Neither has been run on a device. This is an experimental decoder for controlled assets. Broader malformed-input tests, device coverage and a real renderer are still needed before shipping it.
