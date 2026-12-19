# HD encoder on all 183 review windows

Historical measurements. See the [current encoder review](../../../hd/review/README.md).

The [earlier eight-candidate HD encoder](../../../hd/README.md#earlier-eight-candidate-results) saved **15.56%** against MPEG-1 at matched YUV PSNR over 16,214 frames. It beat MPEG-1 on 173 of 183 windows. Median savings were 26.94%. Only 29 windows reached the original 40% target.

| Source group | Videos | Matched saving | Smaller than MPEG-1 |
| --- | ---: | ---: | ---: |
| All eligible review videos | 183 | 15.56% | 173 |
| Earlier comparison | 48 | 15.82% | 45 |
| Additional videos | 135 | 15.49% | 128 |
| 720 lines | 99 | 13.58% | 91 |
| 1080 lines | 84 | 16.66% | 82 |
| Gaming | 33 | 12.28% | 30 |
| Sports | 11 | 9.74% | 8 |
| Least motion | 45 | 31.29% | 45 |
| Most motion | 46 | 9.48% | 39 |

The encoder produced 418,745,520 bytes against 495,906,609 estimated for MPEG-1. The [earlier one-pass experiment](../../rebuild/README.md) saved 8.58% at its own matched quality. Against that build the HD encoder used 1.79% fewer actual bytes and improved mean PSNR by 0.168 dB. Both size and quality improved together on 99 of 183 windows. The extended two-pass build saved 16.56% against MPEG-1 with a different decoder.

The comparison matches each encoder's own YUV PSNR by interpolating MPEG-1 log bytes between adjacent measured quantizers. All windows had brackets for both zero and two B-frames. Comparing only the closest measured MPEG-1 file gives a 20.95% saving with a mean absolute PSNR difference of 0.150 dB. That quality mismatch matters at this operating point.

Removing one creator at a time put total savings between 15.30% and 16.12%. The 2.5th and 97.5th percentiles over 5,000 creator bootstrap resamples were 13.17% and 18.40%. The sample covers previously compressed, opaque 30 fps video, with one 2–4 second window per source. It includes 98 at 1280×720, one at 960×720, 78 at 1920×1080 and six at 1440×1080. The 55 reserved sources stayed out of testing.
