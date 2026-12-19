const { chromium } = require(process.env.PLAYWRIGHT_CORE || "playwright-core");
const http = require("http"),
  fs = require("fs");
const assets = new Set([
  "/band.js",
  "/player.js",
  "/movie.js",
  "/file.js",
  "/movie.wasm",
  "/decode.js",
  "/decoder.js",
  "/worker.js",
  "/pata.wasm",
  "/shared.wasm",
]);
module.exports = async function browser(run, serve, isolated = true) {
  const server = http.createServer((req, r) => {
    if (isolated) {
      r.setHeader("Cross-Origin-Opener-Policy", "same-origin");
      r.setHeader("Cross-Origin-Embedder-Policy", "require-corp");
    }
    if (req.url === "/") return r.end("<!doctype html><title>Pata</title>");
    if (assets.has(req.url)) {
      r.setHeader(
        "Content-Type",
        req.url.endsWith(".js") ? "text/javascript" : "application/wasm",
      );
      return r.end(fs.readFileSync(req.url.slice(1)));
    }
    if (serve) return serve(req, r);
    r.writeHead(404).end();
  });
  await new Promise((ok) => server.listen(0, "127.0.0.1", ok));
  let b;
  try {
    b = await chromium.launch({
      headless: true,
      executablePath: process.env.CHROMIUM,
    });
    console.log(b.version());
    const p = await b.newPage();
    p.on("pageerror", (e) => console.error(e));
    await p.goto("http://127.0.0.1:" + server.address().port);
    await run(p);
  } finally {
    if (b) await b.close();
    server.closeAllConnections();
    server.close();
  }
};
