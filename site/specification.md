# File specification

A .pata movie starts with a frame rate and a seek index. Each index entry points to one independent video group and its optional stereo Paku packet.

> All [decoders](decoders.md) read PATA v1 video. The format is provisional. Decode trusted game assets only.

## Movie header

All integers are unsigned and little-endian. Offsets start at zero. The first 16 bytes describe the entire movie.

| Byte offset | Type | Contents |
|---:|---|---|
| 0 | 4 bytes | ASCII `PATM` |
| 4 | u32 | Frame rate numerator |
| 8 | u32 | Frame rate denominator |
| 12 | u32 | Total video frames |

The rate ranges from 1 to 240 fps. Its numerator and denominator must each be between 1 and 1,000,000. A movie has at least one frame and at most 2²⁰ groups.

## Seek index

Read `ceil(frames / 30)` consecutive entries immediately after the header. Entry `i` begins at byte `16 + 16 × i` and describes frames starting at `30 × i`. Only the final group can contain fewer than 30 frames.

| Entry offset | Type | Contents |
|---:|---|---|
| 0 | u64 | Absolute byte offset of the segment |
| 8 | u32 | Audio packet length in bytes |
| 12 | u32 | Video group length in bytes |

The segments start immediately after the index and follow each other without gaps. Within each segment, audio comes first. Audio lengths must be zero throughout a silent movie and positive throughout a movie with sound. The last group ends at the end of the file.

For example, a 61-frame movie has three groups of 30, 30 and 1 frame. The first segment starts at byte 64. To show frame 45, read entry 1 at byte 32 and decode from frame 30 through frame 45.

## Timing and sound

Position is measured in 48,000 ticks per second. Each tick corresponds to one stereo sample pair. For zero-based frame `f`, compute the absolute start time and round to the nearest tick, with ties rounded up.

```text
start(f) = round(f × 48000 × denominator / numerator)
```

Subtract successive group boundaries to get the number of pairs in each [Paku](https://kefniark.github.io/paku/specification/) packet. At 30000/1001 fps, 30 frames cover 48,048 ticks. For a silent movie, advance the same clock using elapsed game time.

## Video groups

The following 16-byte header describes a **PATA v1** group. Keep the video variant consistent throughout a movie.

| Byte offset | Type | Contents |
|---:|---|---|
| 0 | 4 bytes | ASCII `PATA` |
| 4 | u16 | Version 1 |
| 6 | u8 | Quantizer 1–63 in bits 0–5, bit 6 zero, alpha flag in bit 7 |
| 7 | u8 | Frame count |
| 8 | u16 | Visible width, multiple of 16 up to 1920 |
| 10 | u16 | Visible height, even and up to 1088 |
| 12 | u32 | Total group bytes including this header |

After the header, 112 five-bit [table selectors](../entropy.go) occupy 70 bytes, packed low bit first. Divide the picture into 16-pixel tile rows, rounding the height up. The band count is the smaller of four and the number of tile rows. Each band has a u32 byte length followed by that many bytes of coded data.

The decoder returns 8-bit Y, U and V planes in display order. Y has the visible dimensions. U and V each have half the width and half the height. See the [reference decoder](../decoder.go) for the picture schedule and band decoding.

## Alpha stream

When bit 7 is set, the last band is followed by a full-resolution mask stream. Start each group with a zero mask and update it in display order. Each frame covers exactly `width × height` samples without padding.

| Opcode | Action |
|---|---|
| 0 | Keep the previous values for a u16 count of 32-pixel spans. |
| 1 | Fill a u16 count of spans with the following byte. |
| 2 | Expand 32 bits to 0 or 255, low bit first. |
| 3 | Copy 32 literal bytes. |
| 4–10 | Read a seed and 32 zigzag differences, using opcode minus three bits each. Add modulo 256. |
| 32–63 | Fill opcode minus 31 samples with the following byte. |

Span counts must be positive. Groups without a mask are opaque. See the [mask decoder](../entropy.go) and the [movie reader](../file.go) for validation.
