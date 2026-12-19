import { decoder } from "./decoder.js";
async function measure({ workers, clips }) {
  const d = await decoder(workers);
  const times = {};
  for (const [key, expected, bench] of clips) {
    const b = new Uint8Array(await (await fetch("/clip/" + key)).arrayBuffer());
    d.packet(b.length).set(b);
    const area = (b[8] + 256 * b[9]) * (b[10] + 256 * b[11]);
    const sizes = [area, area / 4, area / 4, b[6] & 128 ? area : 0];
    const hashInput = new Uint8Array(b[7] * sizes.reduce((a, b) => a + b));
    let pos = 0;
    const samples = [];
    for (let pass = 0; pass <= (bench ? 6 : 0); pass++) {
      let start = performance.now();
      d.open(b.length);
      for (let i = 0; i < b[7]; i++) {
        d.next();
        const end = performance.now();
        if (pass === 0) {
          for (let j = 0; j < 4; j++) {
            hashInput.set(d.plane(j, sizes[j]), pos);
            pos += sizes[j];
          }
        } else samples.push(Math.round(1e6 * (end - start)));
        start = end;
      }
      if (pass === 0) {
        const hash = new Uint8Array(
          await crypto.subtle.digest("SHA-256", hashInput),
        );
        if (
          Array.from(hash, (b) => b.toString(16).padStart(2, "0")).join("") !==
          expected
        )
          throw Error("wrong pixels " + key);
      }
    }
    if (bench) times[key] = samples;
  }
  d.close();
  postMessage({ times });
}
self.onmessage = (e) =>
  measure(e.data).catch((err) => postMessage({ error: err.stack }));
