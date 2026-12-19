import { Application, Assets, Sprite } from './pixi.min.mjs'
import { Movie } from './movie.js'
import { hz } from './file.js'
import { movieSprite } from './sprite.js'

const play = document.querySelector('#play')
const mute = document.querySelector('#mute')
const progress = document.querySelector('progress')
const status = document.querySelector('output')

async function start() {
  const app = new Application()
  await app.init({ width: 960, height: 540, preference: 'webgl' })
  document.querySelector('#scene').append(app.canvas)

  // One static skyline and two copies of a looping rooftop.
  const sky = new Sprite(await Assets.load('sky.png'))
  const track = await Assets.load('track.png')
  const left = new Sprite(track)
  const right = new Sprite(track)
  for (const layer of [sky, left, right]) {
    layer.texture.source.scaleMode = 'nearest'
    layer.scale.set(2)
  }

  const audio = new AudioContext()
  const gain = audio.createGain()
  gain.connect(audio.destination)
  const movie = await Movie.open(audio, await fetch('flight.pata'), {
    loop: true, destination: gain,
  })
  const runner = movieSprite(movie)
  const duration = movie.samples / hz
  runner.sprite.position.set(160, 60)
  app.stage.addChild(sky, left, right, runner.sprite)

  // The movie's Paku audio clock drives both the video and the scene.
  let playing = false
  function tick() {
    try {
      runner.poll()
      const phase = movie.position / movie.samples
      left.x = -Math.floor((phase * 2 % 1) * app.screen.width)
      right.x = left.x + app.screen.width
      progress.value = phase
      status.value = (movie.position / hz).toFixed(1) + ' / ' + duration + ' s'
    } catch (error) {
      app.ticker.remove(tick)
      movie.close()
      failed(error)
    }
  }
  // The first play must come from a browser user gesture.
  play.disabled = mute.disabled = false
  play.onclick = async () => {
    play.disabled = true
    try {
      if (playing) movie.pause()
      else await movie.play()
      playing = !playing
      play.textContent = playing ? 'Pause' : 'Play'
      play.disabled = false
    } catch (error) {
      failed(error)
    }
  }
  mute.onclick = () => {
    gain.gain.value = gain.gain.value ? 0 : 1
    mute.textContent = gain.gain.value ? 'Mute' : 'Unmute'
  }
  app.canvas.onclick = () => play.click()
  window.onkeydown = event => {
    if (event.repeat || event.ctrlKey || event.altKey || event.metaKey) return
    if (event.code === 'Space') {
      event.preventDefault()
      play.click()
    }
    if (event.code === 'KeyM') mute.click()
  }
  window.onpagehide = event => {
    if (event.persisted) return
    app.ticker.remove(tick)
    movie.close()
    audio.close()
    app.destroy(true, { children: true, texture: true, textureSource: true })
  }
  app.ticker.add(tick)
  tick()
}

function failed(error) {
  console.error(error)
  play.disabled = mute.disabled = true
  status.value = 'Playback failed'
}

start().catch(failed)
