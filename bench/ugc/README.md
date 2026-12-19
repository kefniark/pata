# HD video corpus

[Review and results](review.md) · [Selection](manifest.csv) · [Quality checks](audit.csv) · [Test windows](windows.csv) · [Protocol](protocol.md)

Use this corpus to check compression on previously compressed 30 fps video. Use [AOM HD](../encoder-audit.md) as a separate check and [the bundled 180p samples](../README.md) for fast regression tests. Report the suites separately. The old research build used a different encoder and development set.

## What is in this edition?

We froze 239 videos from [YouTube-UGC](https://media.withyoutube.com/), a dataset published for [video compression research](https://research.google/pubs/youtube-ugc-dataset-for-video-compression-research/) by Yilin Wang, Sasi Inguva and Balu Adsumilli. The [publisher's credits](https://storage.googleapis.com/ugc-dataset/ATTRIBUTION) list CC BY 4.0 for the selected videos. Each manifest entry carries its credit, URL, immutable object generation, byte length, MD5 and SHA-256. The clips retain their own terms. The repository stores metadata and measurement results. No new video files are included.

| Publisher category | All | Review | Reserved | Unsupported |
|---|---:|---:|---:|---:|
| Gaming | 50 | 33 | 16 | 1 |
| Animation | 34 | 28 | 6 | 0 |
| MusicVideo | 16 | 12 | 4 | 0 |
| LyricVideo | 16 | 11 | 5 | 0 |
| LiveMusic | 16 | 14 | 2 | 0 |
| Sports | 16 | 11 | 5 | 0 |
| HowTo | 16 | 14 | 2 | 0 |
| TelevisionClip | 16 | 11 | 5 | 0 |
| Vlog | 16 | 13 | 3 | 0 |
| NewsClip | 16 | 12 | 4 | 0 |
| CoverSong | 16 | 14 | 2 | 0 |
| Lecture | 11 | 10 | 1 | 0 |
| **Total** | **239** | **183** | **55** | **1** |

### Selection before scoring

1. Join the live [H.264 CRF 10 inventory](https://storage.googleapis.com/ugc-dataset/?prefix=original_videos_h264/&max-keys=3000) to the [raw inventory](https://storage.googleapis.com/ugc-dataset/?prefix=original_videos/&max-keys=3000) and credits. At selection time there were 1,068 raw IDs and 1,048 corresponding H.264 objects. Every selected ID had both editions. The published inventory changes over time. Use the frozen manifest for repeat runs.
2. Keep the publisher's 720P and 1080P tiers, excluding HDR, VR and VerticalVideo. Visit IDs by ascending SHA-256 of `pata-ugc-v1/` followed by the ID. Keep one example per normalized title and creator pair. Include every eligible Gaming and Animation pair. For the ten other categories take up to eight per tier. Only three 1080P Lecture H.264 objects were available. The resulting mix deliberately favors games and animation. It does not estimate market share.
3. Use NFKC normalization, case folding and collapsed whitespace. The creator column is the first 16 hexadecimal digits of SHA-256 of the normalized uploader name. Assign that creator to the holdout if SHA-256 of `pata-ugc-split-v1/` followed by the normalized name, read as a big-endian integer, is divisible by five. This initially reserved 48 videos.
4. Before scoring, a title review found three game families in both partitions. Move every creator with a case-insensitive match for Betrayer, Minecraft or Assassin's Creed in the credit or first three publisher labels to the holdout. This conservative rule includes possible false positives. The final 55 reserved videos were checked for input quality only. No Pata or MPEG-1 scores were collected for them. Uploader strings can alias the same person. Different creators can depict the same game, so independence by franchise remains uncertain.
5. The [content labels](https://storage.googleapis.com/ugc-dataset/original_videos/Content_label_for_YouTube_UGC_dataset.xlsx) are metadata hints. A label can be wrong. The category column comes from the publisher's ID. Support checks use actual decoded properties. The [window manifest](windows.csv) marks every exclusion. Frame indices are zero-based.

### File and content checks

The full files total 18,254,386,963 bytes. Every downloaded file matched its object size and MD5. All 239 SHA-256 digests and decoded thumbnail sequence digests were distinct. The full decode yielded 142,593 frames with increasing, evenly spaced timestamps. All MP4s were progressive 8-bit YUV420 at 30 fps. Lengths ranged from 237 to 600 frames. Counting every clip as exactly 20 seconds would be incorrect.

Actual dimensions were 1280×720 (115), 1920×1080 (110), 1440×1080 (11), 960×720 (1), 1280×960 (1) and 3840×720 (1). The last is Gaming_720P-324d. Its width exceeds Pata's limit. The 960-line clip belongs to the holdout. The main review contains 99 clips at 720 lines and 84 at 1080 lines. Those groups differ in content.

[Audit code](audit.py) decodes every frame with FFmpeg and records its dimensions, scan mode, format, frame count and timing. It computes simple measurements from 64×36 grayscale area averages. The motion column is mean frame-to-frame RMS change, detail is mean RMS difference between neighboring horizontal pixel pairs, and peak_change is the largest temporal change. A repeated thumbnail is an exact match at this scale. A dark thumbnail averages under 5 on a 0–255 scale. These are screening measures. A cut can increase apparent motion, and a thumbnail can hide small movement.

For near duplicates, compare twenty 16×9 luma signatures at normalized times with up to ten signature positions of shift. A sparse first-frame filter skips large differences. Flag mean RMS distance at most eight over the overlapping signatures. No candidates were flagged. The screen can miss short overlaps, crops, different speeds, overlays and alternate edits. Static, dark and high-motion examples remain in the study.

### Source limitations

All 239 H.264 clips have a fixed 30 fps cadence. The paired [raw headers](raw-headers.csv) report multiple rates. Only 43 display 30 fps, 64 display 29.97 and 66 display 25. The measured H.264 set therefore cannot establish native 60 fps performance. Header checks read only the first 4 KiB per MKV and record FFmpeg's displayed rate. We did not hash the entire raw library.

For the 36 eligible review clips reporting 30 fps, [control.py](control.py) reads the same uncompressed frame ranges. Each raw cluster is checked for CRC, timestamp within one microsecond, block layout and pixel count. All raw windows have their own decoded pixel hashes. This is a secondary sensitivity check on the choice of source edition. It cannot isolate every effect of upstream processing.

This collection has limited coverage of clean engine exports, alpha layers, game UI, sprite sequences and native particle effects. Gameplay captures include overlays, cuts and prior compression. Samples from the same game or uploader can be related. Preserve the holdout for a frozen future candidate. Introducing per-clip tuning or selecting sources after looking at gains invalidates that comparison.

## Reproduce

Run from the repository root. Analysis and input management use Python 3.10+ with the standard library. The codec and paired measurement command use Go. The report opens offline in a browser.

```sh
export PYTHONDONTWRITEBYTECODE=1
python3 -m unittest discover -s bench/ugc
python3 bench/ugc/analyze.py bench/runs/check
python3 bench/ugc/diagnostics.py bench/runs/check
python3 bench/ugc/report.py bench/runs/review.html
```

The commands above use archived measurements. To rerun the encodes use Go 1.27.4, FFmpeg 7.0.2 and curl. The full source audit downloads 18.25 GB in an explicit cache. Run under `bench/runs` or point the cache at scratch disk. A full rerun can take a long time. Start with one input.

```sh
export GOEXPERIMENT=simd CGO_ENABLED=0
mkdir -p bench/runs
go build -o bench/runs/paired ./bench/cmd/paired
python3 bench/ugc/fetch.py bench/runs/cache --id NewsClip_720P-5564
python3 bench/ugc/review.py bench/runs/cache bench/runs/paired bench/runs/one --id NewsClip_720P-5564
```

For a full run use fresh result directories. If interrupted, repeat the same review or control command with `--resume`. The runner checks the build and input hashes before reusing completed cases. Use `--split review` on the fetch command to omit the holdout if the full audit is unnecessary. The raw control fetches approximately 6.46 GB of ranges separately and deletes its temporary excerpts. The main review reads the locked windows in the repository. Each JSON entry records the decoded input hash, sizes, and exact squared errors for Pata and every MPEG trial.

```sh
python3 bench/ugc/fetch.py bench/runs/cache --split all
python3 bench/ugc/audit.py bench/runs/cache bench/runs/audit.csv
diff bench/ugc/audit.csv bench/runs/audit.csv
python3 bench/ugc/headers.py bench/runs/headers.csv
diff bench/ugc/raw-headers.csv bench/runs/headers.csv
python3 bench/ugc/review.py bench/runs/cache bench/runs/paired bench/runs/main
python3 bench/ugc/analyze.py bench/runs/recheck --from-dir bench/runs/main
diff bench/ugc/points.json bench/runs/recheck/points.json
python3 bench/ugc/control.py bench/runs/paired bench/runs/raw
python3 bench/ugc/diagnostics.py bench/runs/recheck --from-dir bench/runs/raw
diff bench/ugc/control.json bench/runs/recheck/control.json
```

Keep generated files outside the tracked benchmark. The analysis checks catch changed inputs and missing scores. Different FFmpeg builds or platforms can change hashes. Investigate discrepancies before accepting a result. Never replace an unavailable or failed source silently.
