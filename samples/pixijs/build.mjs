// Stage a self-contained demo. Keep the worker, ES modules and Wasm together.
import { copyFileSync, mkdirSync, rmSync } from 'node:fs'

process.chdir(import.meta.dirname)
rmSync('dist', { recursive: true, force: true })
mkdirSync('dist', { recursive: true })
for (const file of ['index.html', 'main.js', 'sprite.js']) {
  copyFileSync(file, 'dist/' + file)
}
for (const file of ['movie.js', 'file.js', 'player.js', 'decode.js', 'decoder.js', 'band.js',
                    'movie.wasm', 'pata.wasm', 'shared.wasm', 'PAKU-LICENSE']) {
  copyFileSync('../../bench/runs/zig/' + file, 'dist/' + file)
}
for (const file of ['sky.png', 'track.png']) {
  copyFileSync('../assets/' + file, 'dist/' + file)
}
copyFileSync('../../site/assets/flight.pata', 'dist/flight.pata')
copyFileSync('../../LICENSE', 'dist/PATA-LICENSE')
copyFileSync('node_modules/pixi.js/dist/pixi.min.mjs', 'dist/pixi.min.mjs')
copyFileSync('node_modules/pixi.js/LICENSE', 'dist/PIXI-LICENSE')
