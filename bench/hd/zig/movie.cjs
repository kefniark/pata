const browser = require("./browser.cjs"),
  fs = require("node:fs"),
  assert = require("node:assert/strict");
const bytes = fs.readFileSync(process.argv[2]);
const boundary = Number(bytes.readBigUInt64LE(32));
let ranges = 0;
let silentRequests = 0;
browser(
  async (p) => {
    await p.setContent("<button>Play</button>");
    await p.evaluate(async () => {
      const { Movie } = await import("/movie.js");
      const { Player } = await import("/player.js");
      document.querySelector("button").onclick = () =>
        (window.test = (async () => {
          const ctx = new AudioContext(),
            sleep = (ms) => new Promise((r) => setTimeout(r, ms));
          const buffers = [];
          const create = ctx.createBuffer.bind(ctx);
          ctx.createBuffer = (...args) => {
            const b = create(...args);
            buffers.push(b);
            return b;
          };
          for (const url of ["/all", "/silent"]) {
            const player = new Player(url);
            try {
              await player.ready;
              let count = 0;
              const limit = performance.now() + 4000;
              while (!player.ended && performance.now() < limit) {
                if (!player.poll(() => count++)) await sleep(1);
              }
              if (count !== 95)
                throw Error("Video-only player length " + count);
            } finally {
              player.close();
            }
          }
          // The demo streams one response, then reuses it for seeks and replay.
          const silent = await Movie.open(null, await fetch("/silent"));
          try {
            if (silent.hasAudio || silent.samples !== 152152)
              throw Error("Silent file metadata");
            await silent.play();
            await sleep(85);
            silent.pause();
            if (silent.position <= 0)
              throw Error("Silent clock did not advance");
            const pos = silent.position;
            await sleep(40);
            silent.poll(() => {});
            if (pos !== silent.position) throw Error("Silent pause");
            await silent.seek(144144);
            if (
              !silent.poll((f) => {
                if (f.index !== 90 || f.y[0] < 128)
                  throw Error("Wrong silent frame");
              })
            )
              throw Error("Silent frame missing");
            await silent.play();
            for (let i = 0; i < 100 && !silent.ended; i++) {
              await sleep(10);
              silent.poll(() => {});
            }
            if (!silent.ended) throw Error("Silent file failed to finish");
            await silent.seek(0);
            if (!silent.poll((f) => {
              if (f.index !== 0) throw Error("Wrong replay frame");
            })) throw Error("Replay frame missing");
          } finally {
            silent.close();
          }
          const m = await Movie.open(ctx, "/slow");
          if (!m.hasAudio) throw Error("Missing movie audio");
          let stall = false,
            blocked = false,
            paused = false,
            frames = [],
            timestamps = [],
            positions = [];
          const start = performance.now();
          try {
            await m.play();
            while (!m.ended && performance.now() - start < 8000) {
              await new Promise(requestAnimationFrame);
              m.poll((frame) => {
                frames.push(frame.index);
                timestamps.push(m.position);
                if (frame.index >= 35 && !blocked) {
                  blocked = true;
                  const end = performance.now() + 120;
                  while (performance.now() < end) {}
                }
              });
              if (m.buffering) stall = true;
              if (!paused && m.position >= 22000) {
                m.pause();
                positions.push(m.position);
                await sleep(100);
                m.poll(() => {});
                positions.push(m.position);
                paused = true;
                await m.play();
              }
            }
            const clicks = [];
            let pos = 0;
            for (const b of buffers) {
              for (const value of b.getChannelData(0)) {
                if (
                  value > 4000 / 32768 &&
                  (!clicks.length || pos - clicks.at(-1) > 500)
                )
                  clicks.push(pos);
                pos++;
              }
            }
            const seeks = [];
            for (const f of [61, 29, 30, 94, 0]) {
              await m.seek(Math.round((f * 48000 * 1001) / 30000));
              m.poll((frame) => seeks.push([frame.index, frame.y[0]]));
            }
            const resident = await Movie.open(
              ctx,
              await (await fetch("/all")).arrayBuffer(),
              { workers: 1 },
            );
            try {
              await resident.seek(48048);
              resident.poll((frame) => seeks.push([frame.index, frame.y[0]]));
            } finally {
              resident.close();
            }
            // The last group has only five frames. Check that the next pass
            // wraps both the sample clock and the displayed frame indices.
            const looping = await Movie.open(ctx, await fetch("/all"), {
              loop: true,
              workers: 1,
            });
            try {
              await looping.seek(144144);
              await looping.play();
              const limit = performance.now() + 2000;
              let wrapped = false;
              while (!wrapped && performance.now() < limit) {
                await sleep(10);
                looping.poll((f) => {
                  if (looping.position < 144144) {
                    if (f.index !== Math.floor((looping.position * 30000 + 14999) / 48048000))
                      throw Error("Loop frame out of sync");
                    wrapped = true;
                  }
                });
              }
              if (!wrapped || looping.ended) throw Error("Movie failed to loop");
            } finally {
              looping.close();
            }
            return {
              frames,
              timestamps,
              positions,
              stall,
              seeks,
              samples: m.samples,
              clicks,
              pos,
            };
          } finally {
            m.close();
            await ctx.close();
          }
        })());
    });
    await p.click("button");
    const result = await p.evaluate(() => window.test);
    const { frames, timestamps, positions, stall, seeks, samples } = result;
    const jumps = frames.flatMap((n, i) =>
      i && frames[i - 1] + 1 < n ? [[frames[i - 1], n]] : [],
    );
    console.log({
      count: frames.length,
      jumps,
      positions,
      stall,
      seeks,
      ranges,
      samples,
    });
    assert.equal(samples, 152152);
    assert.equal(result.pos, samples);
    assert.deepEqual(result.clicks, [16016, 46446, 48048, 97698, 144144]);
    assert.equal(positions.length, 2);
    assert.equal(positions[0], positions[1]);
    assert(stall);
    assert(jumps.length);
    assert.equal(frames.at(-1), 94);
    assert.deepEqual(
      seeks.map((a) => a[0]),
      [61, 29, 30, 94, 0, 30],
    );
    assert.deepEqual(
      seeks.map((a) => a[1] > 128),
      [true, true, true, false, false, true],
    );
    assert.equal(ranges, 5);
    assert.equal(silentRequests, 2); // One each for Player and Movie.
    for (const [i, f] of frames.entries()) {
      if (i) assert(f > frames[i - 1]);
      assert.equal(
        f,
        Math.min(94, Math.floor((timestamps[i] * 30000 + 14999) / 48048000)),
      );
    }
  },
  (req, res) => {
    if (req.url === "/silent") {
      silentRequests++;
      return res.end(fs.readFileSync("silent.pata"));
    }
    if (req.headers.range) {
      ranges++;
      const start = Number(req.headers.range.match(/\d+/)[0]);
      if (start === 80) return res.end(bytes);
      res.writeHead(206, {
        "Content-Range":
          "bytes " + start + "-" + (bytes.length - 1) + "/" + bytes.length,
      });
      return res.end(bytes.subarray(start));
    }
    if (req.url === "/slow") {
      res.write(bytes.subarray(0, 7));
      setTimeout(() => res.write(bytes.subarray(7, boundary)), 10);
      setTimeout(() => res.end(bytes.subarray(boundary)), 1800);
    } else res.end(bytes);
  },
).catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
