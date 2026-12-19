const browser = require("./browser.cjs");
const fs = require("fs");
const cases = fs
  .readFileSync("cases.txt", "utf8")
  .trim()
  .split("\n")
  .map((line) => line.split(" "));
const groups = cases.map(([key]) => fs.readFileSync("cases/" + key + ".pata"));
let gate;
function serve(req, res) {
  if (req.url === "/clip") {
    // Split the first header and hold back 30 groups until the player starts.
    gate = res;
    res.write(groups[1].subarray(0, 7));
    setTimeout(() => res.write(groups[1].subarray(7)), 10);
  } else if (req.url === "/release" && gate) {
    gate.end(Buffer.concat([groups[0], ...groups.slice(2)]));
    gate = null;
    res.end("ok");
  } else if (req.url === "/one") res.end(groups[0]);
  else if (req.url === "/four") res.end(groups[3]);
  else if (req.url === "/bad-tail")
    res.end(Buffer.concat([groups[1], groups[0].subarray(0, 18)]));
  else res.writeHead(404).end();
}
async function test(page) {
  await page.evaluate(
    async (expected) => {
      const { Player } = await import("/player.js");
      function check(ok, message) {
        if (!ok) throw Error(message);
      }
      const delay = (ms) => new Promise((ok) => setTimeout(ok, ms));
      const timeout = (ms) =>
        delay(ms).then(() => {
          throw Error("Player timed out");
        });
      const p = new Player("/clip", { workers: 4 });
      check(!p.poll(() => {}), "early poll");
      await Promise.race([p.ready, timeout(5000)]);
      check(p.workers === (crossOriginIsolated ? 4 : 1), "worker fallback");
      check(p.bufferedFrames === 2, "startup depth");
      await fetch("/release");
      await delay(30);
      check(p.bufferedFrames === 2, "producer overran queue");
      let index = 0;
      for (const [key, sha] of expected) {
        const n = Number(key.slice(-2));
        const bytes = [];
        for (let i = 0; i < n; i++) {
          const deadline = performance.now() + 3000;
          while (
            !p.poll((f) => {
              check(f.index === index++, "picture order");
              for (const plane of [f.y, f.u, f.v, f.a])
                if (plane) bytes.push(plane.slice());
            })
          ) {
            check(!p.ended && performance.now() < deadline, "missing picture");
            await delay(1);
          }
        }
        const digest = new Uint8Array(
          await crypto.subtle.digest(
            "SHA-256",
            await new Blob(bytes).arrayBuffer(),
          ),
        );
        check(
          Array.from(digest, (b) => b.toString(16).padStart(2, "0")).join(
            "",
          ) === sha,
          "wrong pixels " + key,
        );
      }
      for (let i = 0; i < 100 && !p.ended; i++) await delay(2);
      check(p.ended && !p.poll(() => {}), "end of stream");
      p.close();
      const one = await (await fetch("/one")).arrayBuffer();
      const single = new Player(one);
      await single.ready;
      check(
        single.bufferedFrames === 1 && single.poll(() => {}) && single.ended,
        "single frame",
      );
      single.close();
      const four = new Player("/four", { buffered: false, workers: 3 });
      await four.ready;
      check(four.bufferedFrames === 1, "one-slot mode");
      let failed = false;
      try {
        four.poll(() => {
          throw Error("upload failed");
        });
      } catch (err) {
        failed = err.message === "upload failed";
      }
      check(failed, "upload exception lost");
      for (let i = 1; i < 4; i++) {
        const deadline = performance.now() + 3000;
        while (!four.poll((f) => check(f.index === i, "upload recovery"))) {
          check(performance.now() < deadline, "stranded slot");
          await delay(2);
        }
      }
      four.close();
      const canceled = new Player("/one");
      canceled.close();
      canceled.close();
      await canceled.ready.then(
        () => check(false, "cancel"),
        (err) => check(err.name === "AbortError", "cancel reason"),
      );
      const oversized = await (await fetch("/one")).arrayBuffer();
      new DataView(oversized).setUint32(12, 32 * 1024 * 1024 + 1, true);
      for (const src of [
        oversized,
        "/missing",
        new ArrayBuffer(0),
        new ArrayBuffer(15),
        new ArrayBuffer(16),
      ]) {
        const bad = new Player(src);
        await bad.ready.then(
          () => check(false, "accepted invalid source"),
          () => {},
        );
        bad.close();
      }
      const tail = new Player("/bad-tail");
      await tail.ready;
      check(
        tail.poll(() => {}) && tail.poll(() => {}),
        "lost valid frames before error",
      );
      for (let i = 0; i < 100; i++) {
        try {
          tail.poll(() => {});
        } catch (e) {
          check(e.message.includes("Truncated"), "wrong error");
          tail.close();
          return;
        }
        await delay(2);
      }
      throw Error("missing truncation error");
    },
    [cases[1], cases[0], ...cases.slice(2)],
  );
}
(async () => {
  for (const isolated of [true, false]) {
    await browser(test, serve, isolated);
    console.log("Player passed 31 groups and HTTP tests, isolation", isolated);
  }
})();
