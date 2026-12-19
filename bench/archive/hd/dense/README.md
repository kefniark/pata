# Dense coefficient decoding

Historical measurements. See the [current encoder review](../../../hd/review/README.md).

Keep the PATA v1 reader. The two proposed packet formats produced the same decoded images but offered little single-worker benefit.

In the [183-video motion review](../../../hd/review/README.md), 73.80% of 594,112,065 coefficient symbols belonged to blocks with at least eight nonzero tokens. Keyframe DC is separate. Of 227.8 million encoded gaps, 61.87% were one or two positions. Of 190.9 million magnitudes above one, 75.52% represented absolute levels of two or three. The [counts](counts.csv) group blocks by token count into 1, 2–7, 8–15 and 16–64. The run and level columns index unary prefix length. Instrumentation ran in a separate serial process per clip.

The timing control uses the original [refinement encoder](../../ideas/scale/refine/README.md) on the 24 short clips so all timing variants have identical motion and residuals. The six largest pilot packets accounted for 18.74 million of 25.79 million tokens. Their [Go CPU profile](profile.txt) attributed 36.15% of samples to coefficient decoding, 27.39% to applying residuals and 16.93% to motion rendering. The profile included a hash pass and ten replays per clip during background encoding. Percentages indicate where to investigate.

## Packet experiments

| Reader | Bytes | Decisions | CPU ms/frame | CPU saved | Largest six ms/frame | Largest six CPU saved |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| HD control | 17,487,232 | 89 | 3.670 | — | 7.220 | — |
| Joint stop and suffix | 17,487,156 | 90 | 3.614 | 1.52% | 7.064 | 2.15% |
| Separate token state | 17,487,244 | 89 | 3.723 | −1.45% | 7.331 | −1.54% |

- Joint stop and suffix combines a prefix stop and the first magnitude suffix bit into one three-way rANS step. It covers coefficient tails, motion and DC. It saves one update per nonzero magnitude at the cost of computing two probability intervals. It adds 205 decoder body tokens and exceeds the decision target. The overall gain ranged from −0.20% to +3.81% between trials.
- Separate token state sends coefficient tokens through the existing literal state, leaving binary decisions on the other state. The two states share a refill stream. It slowed all six largest streams on average.
- These experiments use temporary markers 06 and 07. Search prices stayed fixed. SHA-256 over decoded YUV matched the control on all 720 frames. Neither format is enabled in the HD build.

The [timings](timing.csv) used Linux on a Ryzen 7 5700U, Go 1.27.4, standard-library SIMD, CGO disabled and one worker. The three processes ran simultaneously after encodes had finished. They rotated across logical CPUs 0, 6 and 12, reversing clip order on the middle trial. Each fresh process checked decoded output before five warm replays. Average the three median CPU times per clip and give each clip equal weight.

## Preliminary screen

The [screen](screen.csv) compared seven PATA v1 changes on the six largest pilot streams during the full review. Neither branchless adaptive-bit variant improved CPU. A mask cost 1.22% and shared state selection cost 2.38%. Manually inlining symbol decoding, grouping the three table bytes in a slice and narrowing coefficient arithmetic changed CPU by less than 0.4%. A short-tail shortcut saved 0.93% and a scan-density table saved 1.16%. These differences are too small to rely on under concurrent load.
