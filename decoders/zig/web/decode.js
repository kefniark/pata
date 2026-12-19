import { decoder } from "./decoder.js";

import { stream, Index } from "./file.js";

function open(d, packet) {
  const h = new DataView(packet.buffer, packet.byteOffset, 16);
  const width = h.getUint16(8, true),
    height = h.getUint16(10, true);
  const count = packet[7],
    alpha = Boolean(packet[6] & 128);
  d.open(packet.length);
  return { width, height, count, alpha };
}

// Movie sends complete indexed groups to the worker. A standalone
// Player can also consume a full .pata file and skip its soundtrack.
async function* groups(d, source) {
  if (source.groups instanceof ReadableStream) {
    for await (const group of source.groups) {
      const packet = d.packet(group.byteLength);
      packet.set(group);
      yield open(d, packet);
    }
    return;
  }
  const cancel = new AbortController();
  try {
    const read = await stream(source, 0, cancel.signal);
    let head = await read(16, undefined, true);
    if (head && new DataView(head.buffer).getUint32(0) === 0x5041544d) {
      // PATM
      const index = await Index.open(read, source, head);
      for (let i = 0; i < index.groups; i++) {
        const { video } = await index.segment(read, i, d);
        yield open(d, video);
      }
      return;
    }
    while (head) {
      d.packet(16).set(head);
      const packet = d.packet(d.groupSize());
      await read(packet.length - 16, packet.subarray(16));
      yield open(d, packet);
      head = await read(16, head, true);
    }
  } finally {
    cancel.abort();
  }
}

async function play({ source, workers, depth, skip }) {
  const slots = Array(depth).fill(null);
  let waiting;
  self.onmessage = ({ data }) => {
    if (waiting) {
      const deliver = waiting;
      waiting = null;
      deliver(data);
    } else slots.push(data);
  };
  const d = await decoder(workers);
  let index = 0;
  try {
    for await (const { width, height, alpha, count } of groups(d, source)) {
      const area = width * height;
      const sizes = [area, area / 4, area / 4, alpha ? area : 0];
      const size = area * (alpha ? 2.5 : 1.5);
      for (let i = 0; i < count; i++) {
        // One frame may finish decoding while both presentation slots are in use.
        if (index < skip) {
          d.next();
          index++;
          continue;
        }
        if (depth === 2) d.next();
        let buffer = slots.length
          ? slots.pop()
          : await new Promise((resolve) => (waiting = resolve));
        if (depth === 1) d.next();
        if (!buffer || buffer.byteLength < size) buffer = new ArrayBuffer(size);
        const out = new Uint8Array(buffer);
        let offset = 0;
        for (let j = 0; j < sizes.length; j++) {
          out.set(d.plane(j, sizes[j]), offset);
          offset += sizes[j];
        }
        self.postMessage({ buffer, width, height, alpha, index: index++ }, [
          buffer,
        ]);
      }
    }
    if (!index) throw Error("Empty Pata clip");
    self.postMessage({ done: true });
  } finally {
    d.close();
  }
}
self.onmessage = ({ data }) =>
  play(data).catch((err) => self.postMessage({ error: String(err) }));
