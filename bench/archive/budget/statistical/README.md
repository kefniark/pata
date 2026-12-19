# Pricing coefficients with the existing entropy tables

Historical measurements. See the [current encoder review](../../../hd/review/README.md).

This experiment changes how the [HD encoder](../../../hd/README.md) estimates the bits needed by a candidate 8×8 block. It leaves the trellis search, quantizer, motion search, coefficient writer, decoder, group boundaries and packet layout intact. The two pricing changes below form a single trial.

- **Joint symbols.** The writer chooses one of 32 tables for each context after a group is complete. For each candidate symbol, the encoder estimates the extra bits by rerunning that selection on counts from earlier bands with one extra occurrence. This allows a switch away from a table that assigns zero probability to a new symbol. The encoder adds one bit for the sign to the difference in minimum code lengths. With `n` previous observations, the estimate receives weight `n/(n+16)` and the four-bit uniform prior receives the remaining weight.
- **Run and magnitude tails.** The encoder estimates the binary probabilities for the unary length and first suffix bit using the same context indices as the writer. Each binary model starts with 16 observations distributed according to its initial probability. Remaining suffix bits cost one bit each.

The estimates use already committed events in the current group. The actual writer still adapts binary probabilities in sequence and selects its final tables using the entire group. As in the HD baseline, the encoder pools magnitudes of 63 and above into one tail estimate. Only the measured packets determine file size.
