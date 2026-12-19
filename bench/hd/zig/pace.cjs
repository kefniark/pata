// Execute from bench/runs/zig with the directory of pinned 1080p packets.
const browser = require("./browser.cjs"),
  fs = require("fs"),
  path = require("path"),
  crypto = require("crypto"),
  assert = require("assert");
const clips = [],
  files = new Map();
for (const row of fs
  .readFileSync(path.join(__dirname, "../encoding/trials.csv"), "utf8")
  .trim()
  .split("\n")) {
  const [id, variant, , , h, count, , , , , size, sha] = row.trim().split(",");
  if (h !== "1080" || variant !== "baseline") continue;
  const b = fs.readFileSync(path.join(process.argv[2], id + ".pata"));
  assert.equal(b.length, +size);
  assert.equal(crypto.createHash("sha256").update(b).digest("hex"), sha);
  files.set("/clip/" + id, b);
  clips.push([id, Number(count)]);
}
assert.equal(files.size, 24);
assert.equal(
  clips.reduce((a, b) => a + b[1], 0),
  1301,
);
async function test(page) {
  const result = [];
  for (const [i, [id, count]] of clips.entries()) {
    const rows = await page.evaluate(
      async ({ id, count, i }) => {
        const { Player } = await import("/player.js");
        const src = await (await fetch("/clip/" + id)).arrayBuffer();
        const runs = [];
        const order = [1, 2, 4];
        const wait = (ms) => new Promise((ok) => setTimeout(ok, ms));
        const copy = new Uint8Array(1920 * 1080 * 1.5);
        for (let j = 0; j < 3; j++) {
          const workers = order[(i + j) % 3];
          for (const buffered of i % 2 ? [true, false] : [false, true]) {
            const b = src.slice(0);
            const start = performance.now();
            const p = new Player(b, { workers, buffered });
            await p.ready;
            if (p.workers !== workers) throw Error("Worker count mismatch");
            let shown = 0;
            function upload({ index, y, u, v }) {
              if (index !== shown++) throw Error("Frame order");
              copy.set(y);
              copy.set(u, y.length);
              copy.set(v, y.length + u.length);
            }
            if (!p.poll(upload)) throw Error("Missing first frame");
            const t0 = performance.now(),
              ticks = [];
            for (let tick = 1; shown < count; tick++) {
              if (tick > count * 5 || p.ended)
                throw Error("Early end or stalled");
              const due = t0 + (tick * 1000) / 60;
              // Always give worker messages a turn. If the browser resumes
              // after a long pause, do not simulate polls for expired ticks.
              await wait(Math.max(0, due - performance.now()));
              while (performance.now() < due) {}
              const wake = performance.now();
              const skipped = Math.max(
                0,
                Math.floor(((wake - due) * 60) / 1000),
              );
              tick += skipped;
              const ok = p.poll(upload);
              const delivered = performance.now();
              while (performance.now() < delivered + 4) {}
              ticks.push([
                tick,
                Math.round(1000 * (wake - t0)),
                Number(ok),
                Math.round(1000 * (delivered - t0)),
                Math.round(1000 * (performance.now() - t0)),
              ]);
            }
            p.close();
            runs.push({
              id,
              workers,
              buffered,
              start: Math.round((t0 - start) * 1000),
              ticks,
            });
          }
        }
        return runs;
      },
      { id, count, i },
    );
    result.push(...rows);
    console.log(
      i + 1,
      id,
      rows.map((r) => r.ticks.length + 1 - count).join(" "),
    );
    fs.writeFileSync("pace.json", JSON.stringify(result) + "\n");
  }
}
browser(test, (req, r) => {
  if (files.has(req.url)) r.end(files.get(req.url));
  else r.writeHead(404).end();
});
