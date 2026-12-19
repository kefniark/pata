# What changed in the Pata benchmark?

This comparison isolates earlier changes at a fixed 24-frame grouping. For the current default and a larger independent sample, see the [HD review](ugc/review.md) and [input audit](ugc/README.md).

On the same 32 inputs and quantizer settings, the standalone Go encoder used **17.08% more bytes** than the research build and lost **0.52 dB** of mean PSNR. The Go output was larger in 31 cases and lower in PSNR in all 32. This comparison uses Pata files directly, independent of how MPEG-1 is scored.

The old and new benchmarks also differ in source mix, resolution and reference selection. The [per-clip data](results/encoder-audit.csv) let us change one factor at a time. All rows hold grouping at 24 frames. This isolates the earlier results from the subsequent switch to 30 in the streaming encoder.

## Compression relative to MPEG-1

| Clips and encoder | Height | Cases | Total saving | Median saving | Smaller | Pata dB | MPEG-1 dB |
|---|---:|---:|---:|---:|---:|---:|---:|
| Original 32, research encoder | HD | 32 | +29.59% | +44.98% | 32 | 41.01 | 41.02 |
| Original 32, Go with the same per-clip settings | HD | 32 | +13.84% | +21.74% | 29 | 40.49 | 40.57 |
| Original 32, Go at q26 | HD | 32 | +15.07% | +21.42% | 29 | 40.39 | 40.41 |
| Original 32, Go at q26 | 180 | 32 | +21.59% | +27.54% | 31 | 36.96 | 36.92 |
| AOM, Go at q26 | 180 | 23 | +8.73% | +15.68% | 18 | 35.09 | 35.08 |
| AOM, Go at q26 | HD | 23 | -10.70% | +2.50% | 12 | 37.47 | 37.43 |

Total saving is one minus the ratio of total encoded bytes. Median saving weights every clip equally. Positive values mean smaller Pata files. The smaller count is the number of individual wins. PSNR is the mean of per-clip dB values over visible YUV420.

The earlier headline of **40.4%** was a median. The total saving in the same historical run was **26.94%**. For this audit we reselected MPEG-1 references using the same closest-PSNR rule across both sets. This changes the research row to **29.59%**. The historical reference procedure selected a B-frame configuration by interpolated size before choosing a discrete output. The Pata bytes are unchanged.

## Resolution and content

| Clips and encoder | Height | Cases | Total saving | Median saving | Smaller | Pata dB | MPEG-1 dB |
|---|---:|---:|---:|---:|---:|---:|---:|
| Original | 720 | 24 | +16.43% | +22.25% | 21 | 41.43 | 41.45 |
| AOM | 720 | 5 | +15.67% | +21.45% | 5 | 39.12 | 39.09 |
| Original | 1080 | 8 | +13.92% | +20.41% | 8 | 37.27 | 37.31 |
| AOM | 1080 | 18 | -12.10% | -9.77% | 7 | 37.02 | 36.97 |

On the AOM HD run, Pata won 12 of 23 clips but used 62,632,738 bytes against MPEG-1’s 56,579,757. Leaving out any one source still put Pata between 6.8% and 12.7% above MPEG-1 in total bytes. TreesAndGrass, MountainBike and Shaky_Quad produced the largest excesses. Keep them in the results. The 720p and 1080p subsets use different footage, so this does not isolate a resolution threshold.

HD combines 24 cases at 720p and eight at 1080p for the original set. The AOM mix is five at 720p and 18 at 1080p. Compare sets within a resolution. Compare 180p to HD on the same set to see the effect of resizing. These sets differ in more than genre. The original set includes upscales, repeated titles and two separated 24-frame windows. AOM uses consecutive frames and includes previously compressed sources. The compact copies average square blocks on each plane. Neither set estimates the mix of videos in a particular game.

## How the comparisons were made

- **Original inputs**. All 32 raw sources matched the old SHA-256 records. The research column uses the archived hybrid stream sizes and measured PSNR. For the paired Go run, a test-only build used each research stream’s quantizer. The production quality setting stayed fixed at 26. Matching the quantizer does not ensure equal quality, which is why we report the measured distortion.
- **Published inputs**. The [source manifest](sources.csv) identifies all 23 excerpts and their HD and compact pixel hashes. The HD run reused the measured [Pata scores](results/native.csv) and fetched the exact same 48 frames for new MPEG-1 measurements. The mean absolute per-clip PSNR difference was 0.12 dB and the largest was 0.45 dB. Runs use the [benchmark settings](README.md#compact-results).
- **Reference selection**. For each score we searched MPEG-1 q values from 2 to 31 with zero and two B frames, starting at q8 and narrowing each range around the measured PSNR target. We used the closest measured dB value across both searches, breaking ties by file size. Existing points on the identical source and settings were reused. The CSV gives the chosen q and B-frame count. These are single operating points. They cannot establish savings across a full quality curve.
- **Scope**. The original input media and research binaries are outside this repository. The Go implementation lacks some earlier motion-search, split-prediction, transform-selection and band-balancing choices. This comparison measures their combined effect with other implementation changes. It cannot assign a share of the regression to any individual feature.

## Implications

Use the compact suite for quick checks and native sources for claims about HD. Keep a separate gameplay evaluation before making claims about game cutscenes. For encoder work, recover compression on fixed inputs and verify it on independent material. Use the same grouping and reference selection for both sides. A 40% saving in total bytes remains unproven.
