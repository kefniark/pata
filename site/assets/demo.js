import { Movie } from './movie.js'
import { hz } from './file.js'

const stage = document.querySelector('.stage')
const button = document.querySelector('.playback')
const grid = document.querySelector('.grid')
const mute = document.querySelector('.mute')
const audio = new AudioContext()
const volume = audio.createGain()
volume.connect(audio.destination)
const slider = document.querySelector('.player input')
const status = document.querySelector('.track b')
const time = document.querySelector('.track time')
const canvas = stage.querySelector('canvas')
const context = canvas.getContext('2d')
const image = context.createImageData(canvas.width, canvas.height)

// The clip was encoded from straight RGBA. Match Pata's limited-range BT.601
// conversion and copy the borrowed planes before the worker reuses them.
function draw({ width, height, y, u, v, a }) {
  const pixels = image.data
  for (let row = 0; row < height; row++) {
    for (let x = 0; x < width; x++) {
      const i = row * width + x
      const chroma = (row >> 1) * (width >> 1) + (x >> 1)
      const luma = 298 * (y[i] - 16) + 128
      const blue = u[chroma] - 128
      const red = v[chroma] - 128
      pixels[i * 4] = (luma + 409 * red) >> 8
      pixels[i * 4 + 1] = (luma - 100 * blue - 208 * red) >> 8
      pixels[i * 4 + 2] = (luma + 516 * blue) >> 8
      pixels[i * 4 + 3] = a ? a[i] : 255
    }
  }
  context.putImageData(image, 0, 0)
  stage.classList.add('decoded')
}

let clip
let loading
let playing = false
let tick

function update(seconds) {
  slider.value = seconds
  slider.style.setProperty('--progress', (100 * seconds) / slider.max + '%')
  time.textContent = '0:' + String(Math.floor(slider.valueAsNumber)).padStart(2, '0')
}

function setPlaying(active) {
  playing = active
  button.classList.toggle('playing', active)
  button.setAttribute('aria-label', active ? 'Pause demo' : 'Play demo')
}

function failed(error) {
  console.error(error)
  clip?.close()
  clip = null
  setPlaying(false)
  status.textContent = 'Playback failed'
}

function render() {
  try {
    clip.poll(draw)
    update(clip.position / hz)
    if (playing) tick = requestAnimationFrame(render)
  } catch (error) {
    failed(error)
  }
}

// Decode the first two frames while the poster is visible. Passing the response
// lets playback start on the first group and keeps seeks on the same download.
function prepare() {
  loading ??= fetch(new URL('flight.pata', import.meta.url))
    .then(response => Movie.open(audio, response, { loop: true, destination: volume }))
    .then(movie => { clip = movie })
    .finally(() => { loading = null })
  return loading
}

async function control(play, seek) {
  cancelAnimationFrame(tick)
  const focused = document.activeElement
  button.disabled = slider.disabled = true
  try {
    if (play) await audio.resume()
    if (!clip) {
      status.textContent = 'Loading…'
      await prepare()
      status.textContent = 'Pata runs'
    }
    if (seek !== undefined) {
      await clip.seek(Math.min(clip.samples - 1, Math.round(seek * hz)))
    }
    if (play) await clip.play()
    else clip.pause()
    setPlaying(play)
    render()
  } catch (error) {
    failed(error)
  } finally {
    button.disabled = slider.disabled = false
    if (document.activeElement === document.body && (focused === button || focused === slider)) {
      focused.focus({ preventScroll: true })
    }
  }
}

button.disabled = slider.disabled = false
button.addEventListener('click', () => control(!playing))
slider.addEventListener('input', () => {
  cancelAnimationFrame(tick)
  clip?.pause()
  update(slider.valueAsNumber)
})
slider.addEventListener('change', () => control(playing, slider.valueAsNumber))
mute.addEventListener('click', () => {
  const muted = mute.getAttribute('aria-pressed') !== 'true'
  mute.setAttribute('aria-pressed', String(muted))
  mute.title = muted ? 'Unmute music' : 'Mute music'
  volume.gain.setTargetAtTime(muted ? 0 : 1, audio.currentTime, 0.008)
})
grid.addEventListener('click', () => {
  grid.setAttribute('aria-pressed', String(stage.classList.toggle('checkered')))
})

// A failed background request can be retried on Play.
prepare().catch(() => {})
