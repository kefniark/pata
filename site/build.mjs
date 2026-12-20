import { createHash } from 'node:crypto'
import { cpSync, mkdirSync, readdirSync, readFileSync, renameSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { Marked } from 'marked'

process.chdir(import.meta.dirname)
const repo = 'https://github.com/kefniark/pata'
const pages = [
  ['', 'Overview', 'index.md'],
  ['performance', 'Performance', 'performance.md'],
  ['quality', 'Quality', 'quality.md'],
  ['specification', 'File specification', 'specification.md'],
  ['decoders', 'Decoders', 'decoders.md'],
  ['benchmark', 'Benchmark', 'benchmark.md'],
]

const read = (file) => readFileSync(file, 'utf8')
const template = (file, data) => read(file).replace(/{{(\w+)}}/g, (_, key) => data[key])
const escape = (text) => text.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;')
const slug = (text) =>
  text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')

rmSync('dist', { recursive: true, force: true })
cpSync('assets', 'dist/assets', { recursive: true })
for (const name of ['pata.svg', 'codec-map.svg']) cpSync('../branding/' + name, 'dist/assets/' + name)
for (const font of ['dm-sans', 'outfit']) {
  const base = 'node_modules/@fontsource-variable/' + font
  cpSync(`${base}/files/${font}-latin-wght-normal.woff2`, `dist/assets/${font}.woff2`)
  cpSync(base + '/LICENSE', `dist/assets/${font}-license.txt`)
}
cpSync('../LICENSE', 'dist/assets/LICENSE.txt')
cpSync('../bench/runs/zig/PAKU-LICENSE', 'dist/assets/PAKU-LICENSE.txt')
for (const name of ['movie.js', 'file.js', 'player.js', 'decode.js', 'decoder.js', 'band.js',
                    'movie.wasm', 'pata.wasm', 'shared.wasm']) {
  cpSync('../bench/runs/zig/' + name, 'dist/assets/' + name)
}

// Keep the sample, ES modules, worker and Wasm on the same revision. Changing
// the directory versions every relative import, including those in the worker.
const revision = createHash('sha256')
for (const name of readdirSync('dist/assets').sort()) {
  revision.update(name).update(readFileSync(join('dist/assets', name)))
}
const assets = `assets-${revision.digest('hex').slice(0, 16)}/`
renameSync('dist/assets', 'dist/' + assets)

// The overview uses Markdown horizontal rules to separate the hero, metrics and guide.
function overview(md, source) {
  const [intro, stats, guide] = source.split('\n---\n').map((part) => md.parse(part))
  return template('home.html', { assets, intro, stats, guide })
}

// summary.csv contains numeric values and unquoted identifiers.
const names = { pata: 'Pata', mpeg1: 'MPEG-1', mpeg2: 'MPEG-2', h264: 'H.264', vp9: 'VP9' }
const [keys, ...data] = read('../bench/overview/summary.csv').trim().split(/\r?\n/).map(line => line.split(','))
const measurements = data.map(values => Object.fromEntries(keys.map((key, i) => [key, values[i]])))

function comparison() {
  const rows = measurements.filter(row => row.height === 'all' && row.workers === '1' && names[row.codec])
  const metrics = [
    ['bytes', 'Total size', 'MB', 1e6],
    ['wall_ms', 'Time per frame', 'ms', 1],
    ['memory_mib', 'Memory', 'MiB', 1],
  ]
  const controls = metrics.map(([key, label], i) =>
    `<input type="radio" id="${key}" name="metric" ${i === 0 ? 'checked' : ''}><label for="${key}">${label}</label>`)
  const charts = metrics.map(([key, label, unit, scale]) => {
    const max = Math.max(...rows.map(row => row[key]))
    const bars = rows.map(row =>
      `<div>${names[row.codec]}<i style="--size:${100 * row[key] / max}%"></i><span>${(row[key] / scale).toFixed(2)} ${unit}</span></div>`)
    return `<section aria-label="${label}">${bars.join('')}</section>`
  })
  return `<fieldset class="chart"><legend>24 clips · One worker</legend>${controls.join('')}${charts.join('')}</fieldset>`
}

function performance() {
  const heights = ['720', '1080']
  const workers = ['1', '4']
  const codecs = ['pata', 'h264', 'vp9', 'mpeg1', 'mpeg2']
  const samples = measurements.filter(row =>
    heights.includes(row.height) && workers.includes(row.workers) && codecs.includes(row.codec))
  // Keep bar lengths comparable when switching resolutions and worker counts.
  const max = Math.max(...samples.map(row => row.wall_ms))
  function controls(group, values, selected, label) {
    const options = values.map(value => {
      const id = group + value
      return `<input type="radio" name="${group}" id="${id}" ${value === selected ? 'checked' : ''}><label for="${id}">${label(value)}</label>`
    })
    return `<fieldset aria-label="${group}">${options.join('')}</fieldset>`
  }
  function results(height, count) {
    const rows = codecs.map(codec =>
      samples.find(row => row.height === height && row.workers === count && row.codec === codec))
    const [pata, h264, vp9] = rows
    const saving = ref => Math.round(100 * (1 - pata.wall_ms / ref.wall_ms))
    const number = value => Number(value).toFixed(2)
    const body = rows.map(row => `<tr>
      <td>${row === pata ? '<strong>Pata</strong>' : names[row.codec]}</td>
      <td><div><i style="--size:${100 * row.wall_ms / max}%"></i>${number(row.wall_ms)} ms</div></td>
      <td>${number(row.first_ms)} ms</td><td>${number(row.memory_mib)} MiB</td>
    </tr>`)
    return `<div data-height="${height}" data-workers="${count}">
      <p>Pata took <strong>${saving(h264)}% less time per frame than H.264</strong> and <strong>${saving(vp9)}% less than VP9</strong> on average.</p>
      <table><thead><tr><th>Decoder</th><th>Mean/frame</th><th>First frame</th><th>Memory</th></tr></thead>
      <tbody>${body.join('')}</tbody></table>
    </div>`
  }
  return `<div class="performance">
    <div class="filters">
      ${controls('resolution', heights, '720', value => value + 'p')}
      ${controls('workers', workers, '4', value => value === '1' ? '1 worker' : '4 workers')}
    </div>
    <div aria-live="polite">${heights.flatMap(height => workers.map(count => results(height, count))).join('')}</div>
  </div>`
}

for (const [id, name, file] of pages) {
  const root = id ? '../' : './'
  const url = (page) => root + (page ? page + '/' : '')
  const sections = []
  const md = new Marked({
    renderer: {
      heading({ tokens, text, depth }) {
        if (depth === 1 && id) return `<h1>${name}</h1>`
        const anchor = slug(text)
        if (depth === 2) sections.push(`<a href="#${anchor}">${escape(text)}</a>`)
        return `<h${depth} id="${anchor}">${this.parser.parseInline(tokens)}</h${depth}>`
      },
    },
    walkTokens(token) {
      if (token.type === 'image' && token.href.startsWith('../branding/')) {
        token.href = root + assets + token.href.slice('../branding/'.length)
      }
      if (token.type !== 'link' || /^(https?:|#)/.test(token.href)) return
      const [path, hash] = token.href.split('#')
      if (path === 'assets/flight.pata') {
        token.href = root + assets + 'flight.pata'
        return
      }
      const target = relative('.', join(dirname(file), path)).replaceAll('\\', '/')
      const page = pages.find(([, , source]) => target === source)
      if (page) token.href = url(page[0]) + (hash ? '#' + hash : '')
      else {
        const repoPath = relative('..', target).replaceAll('\\', '/')
        const kind = statSync(target).isDirectory() ? 'tree' : 'blob'
        token.href = `${repo}/${kind}/main/${repoPath}` + (hash ? '#' + hash : '')
      }
    },
  })
  const source = read(file)
  const body = id
    ? md.parse(source).replace('<!-- comparison -->', comparison).replace('<!-- performance -->', performance)
    : overview(md, source)
  const content = id
    ? `<div class="wrap docs">
    <article>${body.replaceAll('<table>', '<div class="table"><table>').replaceAll('</table>', '</table></div>')}</article>
    <aside><nav aria-label="On this page"><b>On this page</b>${sections.join('')}</nav></aside>
    </div>`
    : body
  const nav = pages
    .map(
      ([page, label]) =>
        `<a href="${url(page)}"${page === id ? ' aria-current="page"' : ''}>${label}</a>`,
    )
    .join('')
  const title = id ? name + ' · Pata' : 'Pata · A small video codec for games'
  const description = body
    .match(/<p>([\s\S]*?)<\/p>/)[1]
    .replace(/<[^>]*>|\n/g, (s) => (s === '\n' ? ' ' : ''))
  const html = template('layout.html', {
    root,
    assets: root + assets,
    title,
    nav,
    repo,
    content,
    description: escape(description),
  })
  mkdirSync(join('dist', id), { recursive: true })
  writeFileSync(join('dist', id, 'index.html'), html)
}
console.log(`Built ${pages.length} pages in site/dist`)
