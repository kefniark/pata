// Optional. Render the transparent clip from the same vector art as the poster.
// Run with the Pata CLI path as the argument. Uses the benchmark's browser setup.
const { chromium } = require(process.env.PLAYWRIGHT_CORE || 'playwright-core')
const { readFileSync, writeFileSync, mkdtempSync, rmSync } = require('node:fs')
const { tmpdir } = require('node:os')
const { join } = require('node:path')
const soundtrack = require('./music.cjs')
const { spawn, execFileSync } = require('node:child_process')
const { once } = require('node:events')

async function render() {
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM })
  const dir = mkdtempSync(join(tmpdir(), 'pata-flight-'))
  try {
    const page = await browser.newPage()
    await page.setContent(readFileSync('branding/pata.svg', 'utf8'))
    const audio = join(dir, 'music.s16le')
    const video = join(dir, 'flight.mov')
    writeFileSync(audio, soundtrack())
    // A lossless intermediate preserves the straight alpha and both audio channels.
    const encoder = spawn('ffmpeg', [
      '-loglevel', 'error', '-f', 'rawvideo', '-pix_fmt', 'rgba', '-s', '640x400',
      '-framerate', '24', '-i', '-', '-f', 's16le', '-ar', '48000', '-ac', '2',
      '-i', audio, '-c:v', 'qtrle', '-c:a', 'pcm_s16le', video,
    ], { stdio: ['pipe', 'inherit', 'inherit'] })
    const done = once(encoder, 'close')
    for (let i = 0; i < 240; i++) {
      const frame = await page.evaluate(async (i) => {
        const svg = document.querySelector('svg').cloneNode(true)
        const mascot = svg.querySelector('#mascot')
        svg.replaceChildren(svg.querySelector('defs'), mascot)
        svg.setAttribute('viewBox', '646 -29 640 400')
        svg.setAttribute('width', 640)
        svg.setAttribute('height', 400)

        // Four beats per bar. Open the stack, pass a wink along it, then
        // return to the poster pose. Each frame follows seven ticks later.
        const t = i % 60
        const ease = x => (1 - Math.cos(Math.PI * Math.max(0, Math.min(x, 1)))) / 2
        const spread = ease(t / 16) * ease((60 - t) / 16)
        const stride = 2 * Math.PI * t / 15
        const runner = svg.querySelector('#runner')
        const bounce = 6 * (Math.cos(stride) - 1)
        const drift = 12 * Math.sin(2 * Math.PI * i / 120)
        runner.setAttribute('transform', `translate(${drift} ${bounce}) rotate(7 190 164)`)

        const eye = svg.querySelector('#left-eye')
        for (const [index, name] of ['rear', 'middle', 'front'].entries()) {
          const layer = svg.querySelector('#' + name)
          const offset = t - 23 - 7 * index
          const hop = ease(1 - Math.abs(offset) / 9)
          const x = (index - 1) * 36 * spread
          const y = (1 - index) * 13 * spread - 18 * hop
          const move = `translate(${x} ${y})`
          layer.setAttribute('transform', move + (layer.getAttribute('transform') || ''))

          const limbs = svg.querySelector('#' + name + '-limbs')
          if (limbs) limbs.setAttribute('transform', move)

          // Reveal the same eye on each trailing frame as it slides out.
          let target = eye
          if (name !== 'front') {
            target = eye.cloneNode(true)
            target.removeAttribute('id')
            target.setAttribute('transform', `translate(${98 + index * 32} 134) scale(.88)`)
            target.setAttribute('opacity', ease((spread - .5) * 2))
            layer.append(target)
          }
          if (Math.abs(offset) <= 2) {
            const wink = document.createElementNS(svg.namespaceURI, 'path')
            wink.setAttribute('d', 'M-14-7Q3-6 14 5Q1 3-13 11')
            wink.setAttribute('stroke-width', '7')
            target.replaceChildren(wink)
          }
        }

        const image = new Image()
        image.src = 'data:image/svg+xml,' + encodeURIComponent(new XMLSerializer().serializeToString(svg))
        await image.decode()
        const ctx = new OffscreenCanvas(640, 400).getContext('2d')
        ctx.drawImage(image, 0, 0)
        const pixels = ctx.getImageData(0, 0, 640, 400).data
        return new Uint8Array(pixels.buffer).toBase64()
      }, i)
      if (!encoder.stdin.write(Buffer.from(frame, 'base64'))) await once(encoder.stdin, 'drain')
    }
    encoder.stdin.end()
    const [code] = await done
    if (code !== 0) throw Error('FFmpeg failed')
    execFileSync(process.argv[2], ['encode', video, '--audio', '-o', 'site/assets/flight.pata', '--force'],
      { stdio: 'inherit' })
  } finally {
    rmSync(dir, { recursive: true, force: true })
    await browser.close()
  }
}
render()
