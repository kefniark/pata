# Accounting for motion prediction during encoding

The [HD encoder](../../../encoder.go) now charges a rendered tile one extra estimated bit and a bidirectional blend two more. A skipped tile keeps the copied pixels and avoids both charges. The encoder uses those prices to choose between predictions. The PATA v1 syntax, decoder, memory allocation strategy, SIMD and worker setup are unchanged. The decoder still has [89 decisions](../complexity.csv).

## Compression at matched YUV PSNR

| Review set | Videos | Previous savings | New savings | New median |
| --- | ---: | ---: | ---: | ---: |
| All | 183 | 20.60% | **20.43%** | 29.77% |
| 720p | 99 | 18.95% | 18.79% | 29.94% |
| 1080p | 84 | 21.52% | 21.35% | 29.75% |
| Gaming | 33 | 17.50% | 17.42% | 21.91% |
| Animation | 28 | 21.93% | 21.78% | 30.86% |
| Sports | 11 | 14.42% | 14.23% | 25.16% |

The [refinement control](../../archive/ideas/scale/refine/README.md) used 393,008,496 bytes. The new streams used 393,260,936 bytes, up 0.064%. The matched MPEG-1 estimate changed from 494.99 MB to 494.25 MB. Pata beat MPEG-1 on 178 clips and saved at least 20% on 142. The 20% target applies to the ratio of total bytes. The [per-video table](scores.csv) includes all losses.

Leaving out any single video gives 20.10–21.08% aggregate savings. Resampling 170 creator groups with replacement gives a central 95% range of 18.13–23.21% over 5,000 draws. The 20% result is specific to this corpus. It does not establish a 20% gain for other games.

## Playback and quality

The [paired one-worker trials](../rdc/README.md) saved 8.32% CPU on the 24 short clips and 11.66% on the other 24 longer clips. Each set had 23 wins. The six largest files in each set improved by just 0.78% and 1.16%. Gaming improved 2.65% and 2.75% across two clips per set. Playback timing covers those subsets. The full review below measures compression and quality.

Mean clip PSNR fell 0.0179 dB and mean 8×8 luma SSIM fell 0.000146. Five clips lost more than 0.1 dB. The largest clip loss was 0.157 dB on Animation_1080P-58d3. Of 16,214 frames, 25 lost more than 0.5 dB and none lost 1 dB. The largest frame loss was 0.887 dB on Animation_720P-7b29. The largest loss over 15 consecutive frames was 0.565 dB on LyricVideo_1080P-63d4.

We [checked VMAF and float SSIM](perceptual.csv) on all eight clips losing at least 0.1 dB per clip, 0.5 dB on a frame or 0.001 in mean block SSIM. Both encodes used the same four-worker decoder and FFmpeg libvmaf on the original frames. Clip mean VMAF changed by −0.08 to +0.45 points. These targeted checks cannot estimate average perceptual quality across all clips.

## Reproduction

The [source windows](../../ugc/windows.csv) and [credits](../../ugc/manifest.csv) are unchanged. Only the review split was used. All source and raw hashes were checked. Go 1.27.4 with standard-library SIMD encoded q26 in groups of up to 30 frames including each unpadded tail. The 24 short pilot files reproduced their previously measured motion-only packet hashes. The 24 additional review files also matched their recorded packet hashes.

[Measurements](points.json) include packet hashes, byte counts, per-frame YUV squared errors, luma squared errors and block SSIM in millionths. The [prior measurements](../../archive/ideas/scale/refine/points.json) supply the control. For each clip, interpolate log bytes between adjacent integer MPEG-1 quantizers at the Pata PSNR in each B-frame mode and use the smaller estimate. FFmpeg 7.0.2 supplied five missing points after reproducing the nearest existing point for each. There is no extrapolation.

Run from the Pata root to verify the offline report. The verifier builds [the paired comparison command](../../cmd/paired/main.go) once and checks each encoded packet digest and frame score. The last command optionally re-encodes one clip and downloads its pinned source into a temporary cache. Omit the ID to check every packet and the new MPEG-1 points. Allow about 20 GB of temporary space for the full run.

```sh
study=bench/hd/review
work=$(mktemp -d)
python3 "$study/report.py" "$work/scores.csv"
cmp "$work/scores.csv" "$study/scores.csv"
export GOEXPERIMENT=simd CGO_ENABLED=0
python3 "$study/verify.py" "$work/cache" --id LyricVideo_720P-47a9
```
