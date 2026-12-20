# Quality

Pata preserves transparency exactly and compresses color with some loss. Across 24 short HD clips, it averaged 39.40 dB in YUV PSNR and 92.24 in VMAF.

## Picture quality

Each codec received the same 30 frames from each source. The [comparison](../bench/overview/README.md#software-decoding-to-yuv) used 12 clips at 720p and 12 at 1080p. The table shows the actual files from that test, with each clip weighted equally in the quality averages.

| Codec | Total size | PSNR | VMAF |
|---|---:|---:|---:|
| **Pata** | **17.49 MB** | **39.40 dB** | **92.24** |
| MPEG-1 | 20.45 MB | 39.47 dB | 92.41 |
| MPEG-2 | 20.70 MB | 39.45 dB | 92.64 |
| H.264 | 13.10 MB | 39.40 dB | 90.06 |
| VP9 | 12.24 MB | 39.45 dB | 89.73 |

**PSNR** measures the error between decoded and original samples. **VMAF** estimates perceived quality. Higher scores are better for both. Similar PSNR can still hide visible differences, so compare clips at the size and speed players will see.

## Motion and detail

The encoder searches earlier and later pictures for moving regions. It weighs the cost of reconstructing each tile when choosing a prediction. On the [183-clip review](../bench/hd/review/README.md#playback-and-quality), this change lowered average PSNR by 0.018 dB compared with the previous encoder.

Averages can hide brief changes. Of 16,214 frames, 25 lost more than 0.5 dB and none lost a full decibel. Check fast pans and fine textures frame by frame as well as during playback.

## Transparency

Pata stores an optional eight-bit mask at full resolution. Each 2×2 block shares one pair of color samples. The RGBA encoder gives more weight to opaque pixels so hidden colors cannot bleed into visible neighbors.

The [alpha tests](../bench/alpha.md) checked six synthetic effects at three resolutions, including soft shadows and moving gradients. Every decoded alpha value matched its input. Detailed masks can still cost as much space as raw alpha or slightly more.

### Check a game effect

Use the [prebuilt CLI](index.md#quick-start) to encode straight RGBA, then decode with `--rgba` to retain the mask. Compare the effect over both light and dark backgrounds. Toggle the checkerboard in the [live demo](index.md) for an example.

```sh
pata encode glow.rgba --size 1280x720
pata decode glow.pata --rgba -o preview.rgba
```

For Ebitengine, use [Frame.PremultipliedRGBA](../rgba.go) before uploading to a texture. Use `StraightRGBA` for export. Both helpers assume limited-range BT.601 color.
