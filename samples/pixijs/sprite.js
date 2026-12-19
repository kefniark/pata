import { BufferImageSource, Sprite, Texture } from './pixi.min.mjs'

// Convert the borrowed YUV420 planes before the worker recycles them.
// The sample uses limited-range BT.601 and full-resolution straight alpha.
function writePixels({ width, height, y, u, v, a }, pixels) {
  pixels.fill(0)
  for (let row = 0; row < height; row++) {
    for (let x = 0; x < width; x++) {
      const i = row * width + x
      const alpha = a ? a[i] : 255
      if (!alpha) continue
      const chroma = (row >> 1) * (width >> 1) + (x >> 1)
      const luma = 298 * (y[i] - 16) + 128
      const blue = u[chroma] - 128
      const red = v[chroma] - 128
      // Clamp each channel before premultiplying for PixiJS blending.
      pixels[4 * i] = (luma + 409 * red) >> 8
      pixels[4 * i + 1] = (luma - 100 * blue - 208 * red) >> 8
      pixels[4 * i + 2] = (luma + 516 * blue) >> 8
      pixels[4 * i + 3] = alpha
      if (alpha !== 255) {
        pixels[4 * i] *= alpha / 255
        pixels[4 * i + 1] *= alpha / 255
        pixels[4 * i + 2] *= alpha / 255
      }
    }
  }
}

export function movieSprite(movie) {
  const sprite = new Sprite()
  let source, pixels
  function upload(frame) {
    if (!source) {
      const { width, height } = frame
      pixels = new Uint8ClampedArray(4 * width * height)
      source = new BufferImageSource({
        resource: new Uint8Array(pixels.buffer), width, height,
        format: 'rgba8unorm', alphaMode: 'premultiplied-alpha',
      })
      sprite.texture = new Texture({ source })
    }
    writePixels(frame, pixels)
    source.update()
  }
  return { sprite, poll: () => movie.poll(upload) }
}
