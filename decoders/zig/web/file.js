export const hz = 48000;

// Consume arbitrary HTTP chunks. A server ignoring Range still works by
// discarding the prefix without keeping earlier packets in memory.
export async function stream(source, offset, signal) {
  let chunk, reader;
  if (source instanceof ReadableStream) {
    reader = source.getReader();
    chunk = new Uint8Array();
  } else if (source instanceof ArrayBuffer) {
    chunk = new Uint8Array(source, offset);
  } else {
    // Keep a caller-supplied response readable for seeks in small clips.
    // URLs still use range requests so large movies need no resident copy.
    const response = source instanceof Response
      ? source.clone()
      : await fetch(source, {
          signal,
          headers: offset ? { Range: "bytes=" + offset + "-" } : {},
        });
    if (!response.ok || !response.body)
      throw Error("Movie HTTP " + response.status);
    if (response.status === 206) {
      if (
        !response.headers
          .get("Content-Range")
          ?.startsWith("bytes " + offset + "-")
      )
        throw Error("Incorrect movie range");
    } else if (response.status !== 200) throw Error("Unexpected HTTP response");
    reader = response.body.getReader();
    chunk = new Uint8Array();
    if (response.status === 200 && offset) await read(offset, null);
  }
  async function read(n, out = new Uint8Array(n), allowEOF = false) {
    let pos = 0;
    while (pos < n) {
      if (!chunk.length) {
        const part = await reader?.read();
        if (!part || part.done) {
          if (allowEOF && !pos) return null;
          throw Error("Truncated Pata file");
        }
        chunk = part.value;
      }
      const take = Math.min(n - pos, chunk.length);
      if (out) out.set(chunk.subarray(0, take), pos);
      chunk = chunk.subarray(take);
      pos += take;
    }
    return out;
  }
  return read;
}

// Keep the validated index in Zig memory, followed by one packet and PCM scratch.
export class Index {
  static async open(read, source, header) {
    const { instance } = await WebAssembly.instantiateStreaming(
      fetch(new URL("movie.wasm", import.meta.url)),
    );
    const idx = new Index(),
      a = (idx.api = instance.exports),
      p = (idx.ptr = a.__heap_base.value);
    const head = header ?? (await read(16));
    idx.reserve(p + 16);
    new Uint8Array(a.memory.buffer, p, 16).set(head);
    const size = (idx.size = a.patm_index_size(p, 16));
    if (!size) throw Error("Invalid movie header");
    idx.reserve(p + size);
    const table = await read(size - 16);
    new Uint8Array(a.memory.buffer, p + 16, table.length).set(table);
    const bytes = Number(a.patm_size(p, size));
    if (
      !bytes ||
      (source instanceof ArrayBuffer && bytes !== source.byteLength)
    )
      throw Error("Invalid movie index");
    idx.frames = new DataView(head.buffer).getUint32(12, true);
    idx.groups = (size - 16) / 16;
    idx.hasAudio = !!a.patm_has_audio(p);
    return idx;
  }
  reserve(end) {
    const mem = this.api.memory;
    if (end > mem.buffer.byteLength)
      mem.grow(Math.ceil((end - mem.buffer.byteLength) / 65536));
  }
  entry(i) {
    const v = new DataView(this.api.memory.buffer, this.ptr + 16 * (i + 1), 16);
    return {
      offset: Number(v.getBigUint64(0, true)),
      audio: v.getUint32(8, true),
      video: v.getUint32(12, true),
    };
  }
  async segment(read, i, decoder) {
    const e = this.entry(i);
    if (e.video > 32 * 1024 * 1024) throw Error("Movie group exceeds 32 MiB");
    const packet = await read(e.audio, decoder ? null : undefined);
    const video = await read(e.video, decoder?.packet(e.video));
    if (
      video[7] !== Math.min(30, this.frames - 30 * i) ||
      new DataView(video.buffer, video.byteOffset, 16).getUint32(12, true) !==
        e.video
    )
      throw Error("Invalid movie video group");
    return { packet, video };
  }
  sample(f) {
    return Number(this.api.patm_sample(this.ptr, f));
  }
  frame(s) {
    return this.api.patm_frame(this.ptr, BigInt(s));
  }
  decode(context, i, packet) {
    const start = this.sample(i * 30),
      end = this.sample(i * 30 + 30);
    if (!this.hasAudio) return { start, end };
    const n = end - start,
      a = this.api,
      ptr = this.ptr + this.size;
    const out = ptr + packet.length + (packet.length % 2);
    this.reserve(out + 4 * n);
    new Uint8Array(a.memory.buffer, ptr, packet.length).set(packet);
    if (a.patm_audio(this.ptr, i, ptr, packet.length, out, 2 * n) !== 2 * n)
      throw Error("Invalid movie audio");
    const pcm = new Int16Array(a.memory.buffer, out, 2 * n);
    const buffer = context.createBuffer(2, n, hz);
    for (let c = 0; c < 2; c++) {
      const dest = buffer.getChannelData(c);
      for (let j = 0; j < n; j++) dest[j] = pcm[2 * j + c] / 32768;
    }
    return { start, end, buffer };
  }
}
