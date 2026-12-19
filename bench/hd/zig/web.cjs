const browser = require("./browser.cjs");
const fs = require("fs"),
  crypto = require("crypto"),
  assert = require("assert"),
  path = require("path");
const clips = [],
  files = new Map();
for (const line of fs.readFileSync("cases.txt", "utf8").trim().split("\n")) {
  const [k, digest] = line.split(" ");
  clips.push([k, digest, false]);
  files.set("/clip/" + k, fs.readFileSync("cases/" + k + ".pata"));
}
if (process.argv[2])
  for (const [k, [hash, digest]] of Object.entries(
    require("./manifest.json"),
  ).sort()) {
    const b = fs.readFileSync(path.join(process.argv[2], k + ".pata"));
    assert.equal(crypto.createHash("sha256").update(b).digest("hex"), hash);
    files.set("/clip/" + k, b);
    clips.push([k, digest, true]);
  }
browser(
  async (p) => {
    for (const workers of [1, 2, 4]) {
      const data = await p.evaluate(
        ({ workers, clips }) =>
          new Promise((ok, fail) => {
            const w = new Worker("/worker.js", { type: "module" });
            w.onmessage = ({ data }) => {
              w.terminate();
              data.error ? fail(Error(data.error)) : ok(data.times);
            };
            w.onerror = (e) => fail(Error(e.message));
            w.postMessage({ workers, clips });
          }),
        { workers, clips },
      );
      if (process.argv[2])
        fs.writeFileSync(
          "web" + workers + ".json",
          JSON.stringify(data) + "\n",
        );
      console.log(workers, "workers verified", clips.length, "groups");
    }
  },
  (req, r) => {
    if (files.has(req.url)) r.end(files.get(req.url));
    else r.writeHead(404).end();
  },
);
