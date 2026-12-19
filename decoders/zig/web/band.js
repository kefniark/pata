import { lanes } from "./decoder.js";

self.onmessage = ({
  data: { mod, memory, control, stack, ctx, id, workers },
}) => {
  const api = new WebAssembly.Instance(mod, { env: { memory } }).exports;
  api.__stack_pointer.value = stack;
  const v = new Int32Array(control);
  let seq = 0;
  self.postMessage("ready");
  for (;;) {
    Atomics.wait(v, 0, seq);
    seq = Atomics.load(v, 0);
    try {
      lanes(api, ctx, id, workers, v[1]);
    } catch {
      Atomics.store(v, 3, 1);
    }
    if (Atomics.sub(v, 2, 1) === 1) Atomics.notify(v, 2);
  }
};
