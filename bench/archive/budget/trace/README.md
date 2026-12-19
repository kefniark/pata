# Where the HD bits go

Historical measurements. See the [current encoder review](../../../hd/review/README.md).

This diagnostic uses the [fixed HD build](../../../hd/README.md). It records the symbols that the encoder actually sends for each prediction and quantized residual. No candidate costs, rejected motion vectors or discarded coefficients enter the totals. The runner checks the raw frame hash, encoded byte count and decoded squared errors against the archived control. The traced build spends extra CPU counting events. Use the uninstrumented build for timing.

## Read the columns

[The offline report](report.py) computes shares of **total packet bytes** across the selected clips. It pools raw counts before dividing. The three views below describe the same packets. Adding across views would count data twice. Each view sums to the modeled payload before rounding.

- **Frame role.** Keyframes start a group. Anchors predict from the past. Midpoints use the intermediate reference slot. Leaves use the last slot in the schedule. A short tail can end at an anchor or midpoint. These labels describe the scheduled role, even when no subsequent frame needs that picture. Counts and costs include each picture exactly once.
- **Syntax.** Tile flags indicate skip and residual presence. Mode flags encode the prediction direction and presence of a nonzero motion vector. Vectors are the two signed motion deltas. Block flags indicate each coded transform block. Coefficient costs include DC, low (zigzag indices 1–10), middle (11–36) and high (37–63) frequencies. Each nonzero carries its preceding zero run, level, sign and end flag. Predicted keyframe DC deltas count as DC. The coefficient total includes all four frequency classes. Chroma is a subset of that total.
- **Entropy coding.** Joint symbols signal a nonzero run, level above one and end of block. The uniform sign bit inside the same interval appears separately. Binary bits include prediction flags, signed deltas, block flags and the adaptive parts of the run and level tails. Raw bits cover the remaining literal suffixes.

The inter tile percentages use **inter tile count** as their denominator. A skipped tile copies the past without a residual. A moving tile signals a nonzero vector. An active tile sends a residual. Moving and active can overlap.

The headers, band fields and refill stream have exact byte counts. A group contains a 16-byte header and 70 bytes of table selectors. Each band adds a 4-byte size and two 4-byte rANS states. The modeled cost of each entropy interval is its shift minus the base-two logarithm of its frequency. A literal costs its bit width. Because several symbols share one integer state, individual symbols have no unique byte count. The signed residual in bits equals eight times the refill bytes minus the modeled cost. It includes finite-precision effects and bits held in the two initial decoder states.

## Interpret entropy gaps

For joint symbols, compute empirical entropy separately for each of the 112 contexts in each group, using the observed eight-symbol counts across all bands. Subtract this entropy from the actual selected table's modeled cost, excluding signs. The resulting gap is the most a static table per existing context could recover in modeled bits if exact frequencies were free. The current encoder already picks the cheapest available row for each histogram. Real tables would need signaling and finite precision.

For binary symbols, compute empirical entropy per context **within each band of each group**. This is a retrospective static comparison against a causal adaptive model. It ignores the cost of sending the fitted probabilities. Adaptation can also beat a fixed distribution when the source changes, so this gap can be negative. Neither gap estimates the gain from changing prediction, quantization or contexts.
