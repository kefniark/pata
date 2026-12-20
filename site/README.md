# Pata website

From the repository root, install the pinned tools with mise and run the local preview.

```sh
mise install
mise run site:serve
```

Open <http://127.0.0.1:8000/>. Run `mise run site:build` for a static build in `site/dist/`. The task installs the locked npm dependencies, builds the Zig player and generates all six pages. For changes to Markdown, templates or styles after the first build, run `mise exec -- node site/build.mjs` and refresh.

The [Pages workflow](../.github/workflows/pages.yml) builds on pushes to main or a manual run. Choose **GitHub Actions** as the Pages source in repository settings. The site uses relative links so it can also run under a project subdirectory.

## Editing

- Edit page text in the six Markdown files. The two horizontal rules in [index.md](index.md) separate the introduction, feature links and quick start.
- Link to other pages by Markdown filename. The builder resolves other relative links against the checkout and points them to source files on GitHub.
- The interactive comparisons on Performance and Benchmark read [summary.csv](../bench/overview/summary.csv). Rebuild the [codec map](../bench/overview/README.md#rebuild-the-chart) with `python3 bench/overview/codec_map.py` before building the site. The numeric results in the prose and tables are written by hand.

## Regenerating the demo

The build includes [flight.pata](assets/flight.pata) as a ready-to-play Pata movie. To regenerate it after changing the [mascot](../branding/pata.svg) or [music](music.cjs), put the [prebuilt Pata CLI](../GUIDE.md#quick-start) and FFmpeg on your PATH. Set `CHROMIUM` to a recent Chromium executable and `PLAYWRIGHT_CORE` to the absolute path of a playwright-core installation, as in the [browser tests](../bench/hd/zig/README.md).

```sh
node site/demo.cjs pata
```

This overwrites the ten-second clip. The renderer combines 240 transparent 640×400 frames at 24 fps with four bars of stereo music at 96 BPM. FFmpeg creates a temporary lossless MOV, then Pata encodes the video and Paku soundtrack. If you change dimensions or duration, update [home.html](home.html) and the demo instructions too.
