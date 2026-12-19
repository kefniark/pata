// Original four-bar loop, 96 BPM. Render directly to 48 kHz stereo PCM16LE.
module.exports = function soundtrack() {
  const rate = 48000
  const beat = 60 / 96
  const length = 16 * beat * rate
  const mix = new Float64Array(length * 2)
  const tau = 2 * Math.PI
  const { sin, exp } = Math
  let seed = 42
  const noise = () => (seed = seed * 16807 % 2147483647) / 1073741824 - 1

  // Wrap releases and echoes into the opening bar to keep the seam continuous.
  function voice(at, seconds, gain, pan, sample) {
    const start = Math.round(at * beat * rate)
    for (let i = 0; i < seconds * rate; i++) {
      const t = i / rate
      const a = sample(t) * gain * Math.min(1, t * 400, (seconds - t) * 100)
      const j = 2 * ((start + i) % length)
      mix[j] += a * (1 - pan)
      mix[j + 1] += a * (1 + pan)
    }
  }

  const pitch = n => tau * 440 * 2 ** ((n - 69) / 12)
  const chords = [
    [36, 52, 55, 59, 62], // Cmaj9
    [33, 52, 55, 59, 60], // Am9
    [38, 53, 57, 60, 64], // Dm9
    [31, 53, 57, 59, 64], // G13
  ]
  for (const [bar, [root, ...keys]] of chords.entries()) {
    const b = 4 * bar
    for (const [offset, note] of [[0, root], [1.55, root + 7], [2.55, root + 12]]) {
      const w = pitch(note)
      voice(b + offset, 0.73, 0.15, 0, t =>
        (sin(w*t) + 0.35*sin(2*w*t) + 0.13*sin(3*w*t)) * exp(-4.6*t))
    }
    for (const offset of [0, 1.55, 3.05]) {
      keys.forEach((note, i) => {
        const w = pitch(note)
        voice(b + offset + 0.016*i, 1.36, offset ? 0.029 : 0.041, (i - 1.5) * 0.24, t =>
          sin(w*t + 0.65*exp(-10*t)*sin(2*w*t)) * exp(-3.8*t))
      })
    }
    for (const offset of [0, 2.55]) {
      voice(b + offset, 0.27, 0.14, 0, t =>
        sin(tau * (55*t + 1.7*(1 - exp(-48*t)))) * exp(-19*t))
    }
    for (const offset of [1, 3]) {
      voice(b + offset, 0.12, 0.055, -0.15, t =>
        (noise() + sin(tau*760*t)) * exp(-55*t))
    }
    for (let i = 0; i < 4; i++) {
      let last = 0
      voice(b + i + 0.55, 0.1, 0.019, 0.33, t => {
        const n = noise()
        const high = n - last
        last = n
        return high * exp(-41*t)
      })
    }
  }

  // Mallet melody and a quieter answer on the other side of the stereo field.
  for (const [at, note] of [
    [0, 76], [0.55, 79], [1, 81], [2, 79], [2.55, 74], [3.55, 72],
    [4, 76], [4.55, 79], [5, 83], [6.55, 81], [7, 76],
    [8, 77], [8.55, 81], [9, 84], [10, 81], [10.55, 79], [11.55, 77],
    [12, 74], [12.55, 77], [13, 81], [14, 79], [15, 71], [15.55, 74],
  ]) {
    const w = pitch(note)
    const mallet = t => exp(-5.2*t) * (sin(w*t) + 0.32*exp(-19*t)*sin(3.01*w*t))
    voice(at, 1.0, 0.091, -0.09, mallet)
    voice(at + 0.75, 0.9, 0.017, 0.48, mallet)
  }
  const pcm = Buffer.alloc(mix.length * 2)
  for (let i = 0; i < mix.length; i++) pcm.writeInt16LE(Math.round(27000 * Math.tanh(mix[i])), 2*i)
  return pcm
}
