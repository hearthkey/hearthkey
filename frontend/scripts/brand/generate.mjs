// Regenerates every brand asset from params.json (the key's geometry and
// colours) and wordmark-text.json (the "hearthkey" outlines, baked from Inter
// SemiBold so no viewer needs the font). Run with `pnpm brand`.
//
//   public/favicon.svg                          gradient key on the dark tile
//   public/brand/hearthkey-icon.svg             the same, for app icons
//   public/brand/hearthkey-mark.svg             solid brand orange key, tight viewBox
//   public/brand/hearthkey-mark-gradient.svg    gradient key, tight viewBox
//   public/brand/hearthkey-wordmark-light.svg   key + wordmark for light backgrounds
//   public/brand/hearthkey-wordmark-dark.svg    key + wordmark for dark backgrounds
//   public/brand/hearthkey-wordmark-*-gradient.svg
//   public/brand/hearthkey-banner.svg           gradient wordmark, light text, dark rounded rectangle
//   src/components/platform/Ember/mark.ts       path and gradient for the Ember component
import { createRequire } from 'node:module'
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const root = join(here, '..', '..')
const K = createRequire(import.meta.url)('./key-geometry.cjs')
const params = JSON.parse(readFileSync(join(here, 'params.json'), 'utf8'))
const text = JSON.parse(readFileSync(join(here, 'wordmark-text.json'), 'utf8'))

const EMBER = '#f28c4c' // --color-ember-500 in src/styles.css
const INK = { light: '#1c1917', dark: '#fafaf9' } // wordmark text on a light or dark ground
const { fmt } = K

const key = K.build(params)
const stops = [
  [0, params.color1],
  [params.midStop, params.color2],
  [1, params.color3],
]

function gradientDef(id, g) {
  return (
    `  <defs>\n    <linearGradient id="${id}" gradientUnits="userSpaceOnUse" x1="${fmt(g.x1)}" y1="${fmt(g.y1)}" x2="${fmt(g.x2)}" y2="${fmt(g.y2)}">\n` +
    stops.map(([o, c]) => `      <stop offset="${fmt(o)}" stop-color="${c}"/>\n`).join('') +
    '    </linearGradient>\n  </defs>\n'
  )
}

// Key mark scaled to `height`, placed with its top-left at (x, y). A
// userSpaceOnUse gradient on a transformed element is resolved in that
// element's own coordinates, so the mark keeps its native gradient line.
function placedMark(x, y, height, fill) {
  const b = key.bbox
  const s = height / (b.y2 - b.y1)
  const tx = x - b.x1 * s
  const ty = y - b.y1 * s
  const el = `  <path transform="translate(${fmt(tx)} ${fmt(ty)}) scale(${fmt(s)})" fill-rule="evenodd" fill="${fill}" d="${key.d}"/>\n`
  return { el, width: (b.x2 - b.x1) * s }
}

// `banner` draws the wordmark on a dark rounded rectangle, for READMEs and
// other places that cannot style an image's background themselves.
function wordmark(ground, gradient, banner = false) {
  const pad = banner ? 40 : 8
  const markHeight = 56
  const gap = 18
  const tb = text.bbox
  // The mark is centred on the cap height of the text.
  const baseline = pad + Math.max(markHeight / 2 + text.capHeight / 2, text.capHeight)
  const markTop = baseline - text.capHeight / 2 - markHeight / 2
  const mark = placedMark(pad, markTop, markHeight, gradient ? 'url(#hk-ember-mark)' : EMBER)
  const runX = pad + mark.width + gap - tb.x1
  const width = runX + tb.x2 + pad
  const height = Math.max(baseline + tb.y2, markTop + markHeight) + pad
  // The word "key" sits in the text run's space (origin at its baseline); its
  // gradient spans the same vertical band as the mark so the two ramps match.
  const defs = gradient
    ? gradientDef('hk-ember-mark', K.gradientFor(key.bbox, params.gradAngle)) +
      gradientDef('hk-ember-text', {
        x1: 0,
        y1: markTop - baseline,
        x2: 0,
        y2: markTop + markHeight - baseline,
      })
    : ''
  const runs =
    `  <g transform="translate(${fmt(runX)} ${fmt(baseline)})">\n` +
    `    <path fill="${INK[ground]}" d="${text.hearth.d}"/>\n` +
    `    <path fill="${gradient ? 'url(#hk-ember-text)' : EMBER}" d="${text.key.d}"/>\n` +
    '  </g>\n'
  const back = banner
    ? `  <rect width="${fmt(width)}" height="${fmt(height)}" rx="${fmt(pad / 2)}" fill="${INK.light}"/>\n`
    : ''
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${fmt(width)} ${fmt(height)}" role="img" aria-label="Hearthkey">\n` +
    defs +
    back +
    mark.el +
    runs +
    '</svg>\n'
  )
}

const out = (rel, content) => {
  const p = join(root, rel)
  mkdirSync(dirname(p), { recursive: true })
  writeFileSync(p, content)
  console.log('wrote', rel)
}

const icon = K.svg({ ...params, background: 'tile' }, { size: 0 })
out('public/favicon.svg', icon)
out('public/brand/hearthkey-icon.svg', icon)
out('public/brand/hearthkey-mark.svg', K.svg(params, { tight: true, fill: EMBER, size: 0 }))
out('public/brand/hearthkey-mark-gradient.svg', K.svg(params, { tight: true, size: 0 }))
for (const ground of ['light', 'dark']) {
  out(`public/brand/hearthkey-wordmark-${ground}.svg`, wordmark(ground, false))
  out(`public/brand/hearthkey-wordmark-${ground}-gradient.svg`, wordmark(ground, true))
}
out('public/brand/hearthkey-banner.svg', wordmark('dark', true, true))

const b = key.bbox
const g = K.gradientFor(b, params.gradAngle)
out(
  'src/components/platform/Ember/mark.ts',
  '// Generated by scripts/brand/generate.mjs from scripts/brand/params.json. Do not edit.\n' +
    `export const markViewBox = '${[b.x1, b.y1, b.x2 - b.x1, b.y2 - b.y1].map(fmt).join(' ')}'\n` +
    `export const markAspect = ${fmt((b.x2 - b.x1) / (b.y2 - b.y1))}\n` +
    `export const markPath =\n  '${key.d}'\n` +
    'export const markGradient = {\n' +
    `  x1: ${fmt(g.x1)},\n  y1: ${fmt(g.y1)},\n  x2: ${fmt(g.x2)},\n  y2: ${fmt(g.y2)},\n` +
    '  stops: [\n' +
    stops.map(([o, c]) => `    { offset: ${fmt(o)}, color: '${c}' },\n`).join('') +
    '  ],\n}\n',
)
