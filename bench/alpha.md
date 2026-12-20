# Transparency diagnostics

Run from the repository root with the [Go settings](../GUIDE.md#playback-in-go)
used for the codec.

```sh
go run ./bench/cmd/alpha
go run ./bench/cmd/alpha -width 1280 -height 720
go run ./bench/cmd/alpha -width 1920 -height 1080
go run ./bench/cmd/alpha -width 1280 -height 720 -rgba overlay.rgba
```

The six deterministic [synthetic masks](cmd/alpha/masks.go) exercise hard
edges, subpixel coverage, two moving gradients, a soft black shadow and
overlapping translucent shapes. The default 31 frames exercise a complete
30-frame group and a one-frame restart. Use `-frames` to change the length.
Use `-rgba` for a short, tightly packed straight RGBA clip of any length.
The diagnostic holds the entire source in memory. The normal streaming
encoder only buffers a group.

These tests isolate specific behaviors. The [23 AOM excerpts](README.md)
are opaque and the masks here have simple colors. Neither set establishes
typical alpha overhead for a game. Dense, irregular masks can cost up to
33 bytes per 32 pixels, slightly above raw alpha. Test authored assets
before budgeting storage or frame time.

## Results

Each run checks every decoded alpha value against the input and compares
the SHA-256 digest of premultiplied RGBA across one and four workers.
All alpha values matched at all three sizes. The table shows 720p results
from a Ryzen 7 5700U, Linux amd64, Go 1.27.4 with SIMD enabled and cgo disabled
(`GOEXPERIMENT=simd CGO_ENABLED=0`).

| 31 frames | Color bytes | Extra alpha bytes | Alpha / raw mask | Color only, ms | With alpha, ms | With alpha and RGBA, ms |
|---|---:|---:|---:|---:|---:|---:|
| Hard edge | 74,268 | 246,467 | 0.86% | 0.53 | 0.59 | 2.05 |
| Antialiased edge | 74,678 | 302,099 | 1.06% | 0.54 | 0.59 | 2.07 |
| Smoke | 99,544 | 3,400,171 | 11.90% | 0.64 | 1.22 | 4.12 |
| Fire | 206,664 | 3,456,247 | 12.10% | 1.20 | 1.59 | 3.64 |
| Shadow | 1,022 | 785,405 | 2.75% | 0.33 | 0.51 | 1.59 |
| Translucent layers | 50,476 | 380,083 | 1.33% | 0.50 | 0.58 | 2.83 |

Times are wall milliseconds per frame with one worker, median of five
warm passes in one process. The [CSV](results/alpha.csv) covers both
worker counts at 320×180, 1280×720 and 1920×1080. For the color baseline
the runner removes the mask tail and restores the header of each encoded
group. Color data stays identical. The last timing includes conversion to
a reused premultiplied RGBA buffer. It excludes file I/O, scheduling, GPU
upload and drawing. Only the color bands use the worker pool.

PSNR uses premultiplied RGB at pixels with nonzero source alpha. This
excludes empty margins. Since alpha is exact, the background contribution
is identical on both sides of a source-over comparison. The black shadow
is exact, shown as `+Inf`. Color remains lossy and adjacent visible colors
can still bleed at 4:2:0 resolution.

As a separate regression check, all 23 opaque 320×180 clips encoded to
identical bytes before and after the alpha change with default grouping.
The decoded YUV hashes matched for both worker counts. The core complexity
count rose from 99 to 112, plus 15 for the optional conversion helpers.
