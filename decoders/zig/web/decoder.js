// Worker-only synchronous adapter for the Zig ABI. Every band gets a distinct
// reader and rows. All bands must finish before starting a dependent picture.
export function lanes(api, ctx, id, workers, count) {
  for (let i = id; i < count; i += workers) {
    if (!api.pata_band(ctx, i)) throw Error("Invalid Pata band");
  }
}

export async function decoder(workers) {
  const shared = workers > 1;
  const url = new URL(shared ? "shared.wasm" : "pata.wasm", import.meta.url);
  const mod = await WebAssembly.compileStreaming(fetch(url));
  const imported = shared
    ? new WebAssembly.Memory({ initial: 32, maximum: 1024, shared: true })
    : null;
  const api = new WebAssembly.Instance(
    mod,
    shared ? { env: { memory: imported } } : {},
  ).exports;
  const memory = imported || api.memory;
  const base = api.__heap_base.value;
  const stackSize = 256 * 1024;
  const ctx = base + stackSize * (workers - 1);
  const input = ctx + api.pata_context_size();
  const control = shared ? new SharedArrayBuffer(64) : null;
  const v = shared ? new Int32Array(control) : null;
  const pool = [];
  let heap = new Uint8Array(memory.buffer);
  let bands;
  function reserve(end) {
    if (end <= heap.byteLength) return;
    memory.grow(Math.ceil((end - heap.byteLength) / 65536));
    heap = new Uint8Array(memory.buffer);
  }
  reserve(input + 16);
  function close() {
    for (const t of pool) t.terminate();
  }
  try {
    await Promise.all(
      Array.from(
        { length: workers - 1 },
        (_, i) =>
          new Promise((ok, fail) => {
            const id = i + 1;
            const t = new Worker(new URL("band.js", import.meta.url), {
              type: "module",
            });
            pool.push(t);
            t.onmessage = () => ok();
            t.onerror = (e) => fail(Error(e.message || "Band worker failed"));
            t.postMessage({
              mod,
              memory,
              control,
              stack: base + stackSize * id,
              ctx,
              id,
              workers,
            });
          }),
      ),
    );
  } catch (err) {
    close();
    throw err;
  }
  function packet(size) {
    if (size < 16 || size > 32 * 1024 * 1024)
      throw Error("Invalid or oversized Pata group");
    reserve(input + size);
    return heap.subarray(input, input + size);
  }
  function groupSize() {
    const size = api.pata_group_size(input, 16);
    if (!size) throw Error("Invalid PATA v1 header");
    return size;
  }
  function open(size) {
    const pixels = api.pata_pixels(input, size);
    if (!pixels) throw Error("Invalid PATA v1 header");
    const out = input + size;
    reserve(out + pixels);
    bands = api.pata_open(ctx, input, size, out, pixels);
    if (!bands) throw Error("Invalid Pata group");
  }
  function next() {
    if (!shared) {
      if (!api.pata_next(ctx)) throw Error("Invalid Pata frame");
      return;
    }
    // Control words: generation, band count, unfinished helpers, failed.
    for (;;) {
      if (api.pata_pending(ctx)) {
        v[1] = bands;
        Atomics.store(v, 2, workers - 1);
        Atomics.add(v, 0, 1);
        Atomics.notify(v, 0);
        lanes(api, ctx, 0, workers, bands);
        for (let n; (n = Atomics.load(v, 2)) !== 0;) {
          if (Atomics.wait(v, 2, n, 3000) === "timed-out")
            throw Error("Band worker timed out");
        }
        if (v[3]) throw Error("Invalid Pata band");
      }
      const state = api.pata_join(ctx);
      if (state === 1) return;
      if (!state) throw Error("Invalid Pata frame");
    }
  }
  function plane(i, n) {
    const p = api.pata_plane(ctx, i);
    if (Boolean(p) !== Boolean(n)) throw Error("Unexpected Pata plane");
    return heap.subarray(p, p + n);
  }
  return { packet, groupSize, open, next, plane, close };
}
