// Poll once per media tick. Plane views are borrowed until the callback returns.
export class Player {
  #worker;
  #queue = [];
  #started = false;
  #finished = false;
  #error;
  #polling = false;
  #start;
  #reject;
  #depth;

  constructor(source, { workers = 2, buffered = true, skip = 0 } = {}) {
    if (!Number.isInteger(workers) || workers < 1 || workers > 4)
      throw RangeError("Expected 1 to 4 workers");
    if (!Number.isSafeInteger(skip) || skip < 0)
      throw RangeError("Invalid frame skip");
    const input = source.groups ?? source;
    const resident =
      input instanceof ArrayBuffer || input instanceof ReadableStream;
    if (!resident) source = new URL(source, document.baseURI).href;
    this.workers = globalThis.crossOriginIsolated ? workers : 1;
    this.#depth = buffered ? 2 : 1;
    this.#worker = new Worker(new URL("decode.js", import.meta.url), {
      type: "module",
    });
    this.ready = new Promise((ok, fail) => {
      this.#start = ok;
      this.#reject = fail;
    });
    this.#worker.onerror = (e) =>
      this.#finish(Error(e.message || "Pata worker failed"));
    this.#worker.onmessageerror = () =>
      this.#finish(Error("Invalid Pata worker message"));
    this.#worker.onmessage = ({ data }) => {
      if (this.#finished) return;
      if (data.error) return this.#finish(Error(data.error));
      if (data.done) return this.#finish();
      this.#queue.push(data);
      if (this.#queue.length === this.#depth) this.#begin();
    };
    this.#worker.postMessage(
      { source, workers: this.workers, depth: this.#depth, skip },
      resident ? [input] : [],
    );
  }
  #begin() {
    if (!this.#started) {
      this.#started = true;
      this.#start();
    }
  }
  #finish(err) {
    if (this.#finished) return;
    this.#finished = true;
    this.#worker.terminate();
    this.#error = err;
    if (!this.#started && err) {
      this.#queue.length = 0;
      this.#reject(err);
    } else this.#begin();
  }
  get ended() {
    return this.#finished && !this.#queue.length && !this.#error;
  }
  get bufferedFrames() {
    return this.#queue.length;
  }
  poll(use) {
    if (this.#polling) throw Error("Recursive poll");
    if (!this.#started || !this.#queue.length) {
      if (this.#error) throw this.#error;
      return false;
    }
    const { buffer, width, height, alpha, index } = this.#queue.shift();
    const n = width * height;
    this.#polling = true;
    try {
      use({
        width,
        height,
        index,
        y: new Uint8Array(buffer, 0, n),
        u: new Uint8Array(buffer, n, n / 4),
        v: new Uint8Array(buffer, n + n / 4, n / 4),
        a: alpha ? new Uint8Array(buffer, (3 * n) / 2, n) : null,
      });
    } finally {
      this.#polling = false;
      if (!this.#finished) this.#worker.postMessage(buffer, [buffer]);
    }
    return true;
  }
  close() {
    this.#queue.length = 0;
    if (!this.#finished)
      this.#finish(new DOMException("Player closed", "AbortError"));
    this.#error = null;
  }
}
