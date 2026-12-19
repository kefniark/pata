# Temporal bit allocation trial

Historical measurements. See the [current encoder review](../../../hd/review/README.md).

The [HD encoder](../../../hd/README.md) assigns a lower quantization step to reference frames, which also reduces the cost it assigns to bits. This trial adjusts that cost for each 16×16 tile according to estimated reuse. The quantization steps, motion syntax, group boundaries, picture order, entropy tables and decoder stay unchanged.

## Estimate reuse

The lookahead resolves the decoder's scheduled reference buffers to picture indices. It visits the group in reverse coding order so a picture receives credit for downstream predictions before passing credit to its own references.

For each tile, compare a 4×4 grid of luma samples against the original source pictures for each allowed reference. Start at zero displacement. Search the four axial neighbors at steps of 8, 4, 2 and 1 pixels, stopping at mean absolute error of one luma level or less. The last visible row is repeated for short bottom tiles.

A match with mean absolute error `d` has confidence `c = 0.85 / (1 + (d / 6)²)`. The six-level scale discounts mismatches and the 0.85 cap damps long dependencies. A tile with accumulated credit `r` passes `(1 + r) × c² / sum(c)` to each reference, distributed by area over the overlapping source tiles. The sum includes only the available references. The estimates use source luma and approximate motion. They can miss fast motion, fine texture, occlusion and the actual choice between one or two reconstructed references.

## Apply the estimate

Multiply the original per-bit penalty by `clamp(29 / (step × sqrt(1 + r)), 0.60, 1.45)`. This blends the schedule's existing penalty with a leaf-frame penalty divided by expected reuse. It affects the final motion and residual choices, including the trellis. An unreferenced leaf at step 29 has a multiplier of one. Weakly reused anchor tiles can spend fewer bits. Strongly reused tiles can spend more. The constants are trial assumptions. Total bytes and quality can both change.

The encoder uses the existing buffered group and one float32 per tile per frame, up to 979,200 bytes for 30 frames at 1920×1080. It performs a sparse search per reference without a second encode. There is no additional lookahead past a group boundary.
