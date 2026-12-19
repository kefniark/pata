import { Player } from "./player.js";

import { hz, stream, Index } from "./file.js";

// A seek replaces the entire session. Pending reads and worker messages from
// the old session cannot publish pictures or schedule sound in the new one.
class Session {
  constructor(movie) {
    this.movie = movie;
    this.abort = new AbortController();
    this.queue = [];
  }
  async prepare(sample, read) {
    const { index, source, workers } = this.movie;
    this.position = sample;
    this.cycleStart = 0;
    this.next = index.frame(sample);
    this.group = Math.floor(this.next / 30);
    this.base = this.group * 30;
    this.read =
      read ??
      (await stream(source, index.entry(this.group).offset, this.abort.signal));
    this.abort.signal.throwIfAborted();
    const pipe = new TransformStream(undefined, undefined, {
      highWaterMark: 2,
    });
    this.writer = pipe.writable.getWriter();
    this.video = new Player(
      { groups: pipe.readable },
      {
        workers,
        skip: this.next - this.base,
      },
    );
    this.fill();
    await this.video.ready;
    if (this.error) throw this.error;
  }
  async fill() {
    if (
      this.loading ||
      this.complete ||
      this.queue.length === 3 ||
      this.error ||
      this.abort.signal.aborted
    )
      return;
    this.loading = true;
    const { context, index, loop, source, samples } = this.movie;
    try {
      // Keep one continuous audio timeline and video worker across the seam.
      // The next pass can be scheduled while the last groups are still playing.
      while (this.queue.length < 3) {
        if (this.group === index.groups) {
          if (!loop) break;
          this.read = await stream(source, index.entry(0).offset, this.abort.signal);
          this.abort.signal.throwIfAborted();
          this.group = 0;
          this.cycleStart += samples;
        }
        const i = this.group++;
        const { video, packet } = await index.segment(this.read, i);
        this.abort.signal.throwIfAborted();
        const audio = index.decode(context, i, packet);
        audio.start += this.cycleStart;
        audio.end += this.cycleStart;
        this.queue.push(audio);
        this.schedule();
        await this.writer.write(video);
      }
      if (!loop && this.group === index.groups && !this.complete) {
        this.complete = true;
        await this.writer.close();
      }
    } catch (err) {
      if (!this.abort.signal.aborted) {
        this.error = err;
        this.stop();
        this.writer.abort(err).catch(() => {});
      }
    } finally {
      this.loading = false;
    }
  }
  schedule() {
    const { context, destination, hasAudio } = this.movie;
    if (!this.playing || !this.queue.length) return;
    if (this.origin === undefined) {
      this.until = this.position;
      this.start = hasAudio
        ? context.currentTime + 0.05
        : performance.now() / 1000;
      this.origin = this.start - this.position / hz;
    }
    if (!hasAudio) {
      this.until = this.queue.at(-1).end;
      return;
    }
    for (const q of this.queue) {
      if (q.end <= this.until) continue;
      const when = this.origin + this.until / hz;
      // If the next packet missed its slot, let the device drain to the
      // last scheduled sample. tick() will establish a fresh origin there.
      if (when < context.currentTime) return;
      const node = (q.node = context.createBufferSource());
      node.buffer = q.buffer;
      node.connect(destination);
      node.start(when, (this.until - q.start) / hz);
      this.until = q.end;
    }
  }
  tick() {
    if (this.error) throw this.error;
    const { context, hasAudio } = this.movie;
    if (
      !this.playing ||
      (hasAudio && context.state !== "running") ||
      this.origin === undefined
    )
      return;
    const now = hasAudio
      ? (context.getOutputTimestamp?.().contextTime ??
        context.currentTime - (context.outputLatency || 0))
      : performance.now() / 1000;
    if (now < this.start) return;
    this.start = undefined;
    this.position = Math.max(
      this.position,
      Math.min(this.until, Math.floor((now - this.origin) * hz)),
    );
    while (this.queue.length && this.queue[0].end <= this.position) {
      this.queue.shift().node?.disconnect();
    }
    if (this.position === this.until) this.origin = undefined;
    if (!this.movie.loop && this.position === this.movie.samples) this.playing = false;
    if (!this.complete && this.queue.length < 3 && !this.loading) this.fill();
    this.schedule();
  }
  stop() {
    this.playing = false;
    this.origin = undefined;
    for (const q of this.queue) {
      q.node?.stop();
      q.node?.disconnect();
      q.node = null;
    }
  }
  close() {
    this.stop();
    this.abort.abort();
    this.writer?.abort().catch(() => {});
    this.video?.close();
    this.queue.length = 0;
    this.read = null;
  }
}

export class Movie {
  #session;
  static async open(
    context,
    source,
    { workers = 2, destination = context?.destination, loop = false } = {},
  ) {
    const movie = new Movie();
    if (loop && source instanceof ReadableStream)
      throw Error("Looping needs a replayable source");
    Object.assign(movie, { context, source, workers, destination, loop });
    const s = (movie.#session = new Session(movie));
    try {
      const read = await stream(source, 0, s.abort.signal);
      const index = (movie.index = await Index.open(read, source));
      movie.hasAudio = index.hasAudio;
      if (movie.hasAudio && !context)
        throw Error("Pata soundtrack needs an AudioContext");
      movie.frames = index.frames;
      movie.samples = index.sample(index.frames);
      await s.prepare(0, read);
      return movie;
    } catch (err) {
      movie.close();
      throw err;
    }
  }
  get position() {
    const sample = this.#session.position;
    return this.loop ? sample % this.samples : sample;
  }
  get ended() {
    return this.position === this.samples;
  }
  get buffering() {
    const s = this.#session;
    return !!s.playing && s.origin === undefined;
  }
  async play() {
    const s = this.#session;
    s.abort.signal.throwIfAborted();
    if (s.error) throw s.error;
    if (this.ended) return;
    if (this.hasAudio) await this.context.resume();
    s.abort.signal.throwIfAborted();
    s.playing = true;
    s.schedule();
  }
  pause() {
    const s = this.#session;
    s.tick();
    s.stop();
  }
  async seek(sample) {
    if (!Number.isSafeInteger(sample) || sample < 0 || sample >= this.samples)
      throw RangeError("Movie seek outside clip");
    this.#session.abort.signal.throwIfAborted();
    this.#session.close();
    const s = (this.#session = new Session(this));
    try {
      await s.prepare(sample);
    } catch (err) {
      s.close();
      throw err;
    }
  }
  poll(upload) {
    const s = this.#session;
    s.tick();
    if (
      !s.video ||
      s.abort.signal.aborted ||
      (s.playing && (s.start !== undefined || this.buffering))
    )
      return false;
    const pass = this.loop ? Math.floor(s.position / this.samples) : 0;
    const due = pass * this.frames + Math.min(this.frames - 1, this.index.frame(this.position));
    while (s.next <= due) {
      if (s.video.ended) throw Error("Movie video ended early");
      if (
        !s.video.poll((frame) => {
          frame.index += s.base;
          if (frame.index === due) {
            frame.index -= pass * this.frames;
            upload(frame);
          }
        })
      )
        return false;
      if (s.next++ === due) return true;
    }
    return false;
  }
  close() {
    this.#session.close();
  }
}
