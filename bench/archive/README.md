# Archived encoder studies

These directories retain measurements and offline analyses. The experimental encoders
and their launch scripts have been retired. Start with the [current comparison](../overview/README.md)
or the [183-video compression review](../hd/review/README.md).

| Study | What it measured |
| --- | --- |
| [Rebuild](rebuild/README.md) | Single-pass encoding and reference quality |
| [Partition](partition/README.md) | Adaptive motion partitions |
| [Early HD](hd/full/README.md) | Full review windows and MPEG-1 operating points |
| [Budget](budget/README.md) | Packet costs and encoding effort |
| [Anchor](anchor/README.md) | Motion prediction and search costs |
| [Search experiments](ideas/README.md) | Motion search, restart policy and quality |

The current review uses raw measurements from `hd/full`, `anchor/full` and `ideas` to
interpolate MPEG-1 sizes and verify quality changes. Keep the original clip IDs and hashes intact.
