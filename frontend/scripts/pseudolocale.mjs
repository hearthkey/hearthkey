#!/usr/bin/env node
/**
 * Writes messages/en-XA.json from messages/en.json.
 *
 * The pseudolocale stands in for a real translation until there is a
 * maintainer for one. Every letter gets an accent, so a sentence that is still
 * plain ASCII on screen is a sentence that escaped the catalogue; the text
 * grows by about 40 percent, which is roughly German, so a label that will
 * wrap wraps here first; and the whole is wrapped in brackets, so truncation
 * is visible rather than merely suspected.
 *
 * Anything inside {…} is a parameter and anything inside <…> is a tag name:
 * both are left exactly as they are. Variant messages are transformed pattern
 * by pattern, and their match keys are structure, not text, so they are kept.
 *
 * Run with `pnpm i18n:pseudo`. The output is committed, so the gallery and the
 * tests work without a generate step; CI runs it before the tests to prove it
 * is up to date.
 */
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const source = join(root, 'messages', 'en.json')
const target = join(root, 'messages', 'en-XA.json')

/** One accented stand-in per ASCII letter; the shape stays readable. */
const ACCENTS = {
  a: 'à',
  b: 'ƀ',
  c: 'ç',
  d: 'ð',
  e: 'è',
  f: 'ƒ',
  g: 'ĝ',
  h: 'ĥ',
  i: 'ì',
  j: 'ĵ',
  k: 'ķ',
  l: 'ł',
  m: 'ɱ',
  n: 'ñ',
  o: 'ò',
  p: 'þ',
  q: 'ɋ',
  r: 'ŕ',
  s: 'š',
  t: 'ť',
  u: 'ù',
  v: 'ѵ',
  w: 'ŵ',
  x: 'ҳ',
  y: 'ý',
  z: 'ž',
  A: 'À',
  B: 'Ɓ',
  C: 'Ç',
  D: 'Ð',
  E: 'È',
  F: 'Ƒ',
  G: 'Ĝ',
  H: 'Ĥ',
  I: 'Ì',
  J: 'Ĵ',
  K: 'Ķ',
  L: 'Ł',
  M: 'Ṁ',
  N: 'Ñ',
  O: 'Ò',
  P: 'Þ',
  Q: 'Ɋ',
  R: 'Ŕ',
  S: 'Š',
  T: 'Ť',
  U: 'Ù',
  V: 'Ѵ',
  W: 'Ŵ',
  X: 'Ҳ',
  Y: 'Ý',
  Z: 'Ž',
}

/** Padding words, repeated in order until the string is long enough. */
const FILLER = ['ъеz', 'ïṅ', 'ŵóяđš', 'ӎöгe']

/** How much longer the pseudolocale is than the English, as a fraction. */
const EXPANSION = 0.4

/** Splits a pattern into the runs that may be accented and the ones that may not. */
function segments(text) {
  const out = []
  let i = 0
  let plain = ''
  while (i < text.length) {
    const ch = text[i]
    const close = ch === '{' ? '}' : ch === '<' ? '>' : null
    const end = close ? text.indexOf(close, i) : -1
    if (close && end !== -1) {
      if (plain) out.push({ accent: true, text: plain })
      plain = ''
      out.push({ accent: false, text: text.slice(i, end + 1) })
      i = end + 1
      continue
    }
    plain += ch
    i += 1
  }
  if (plain) out.push({ accent: true, text: plain })
  return out
}

function accent(text) {
  let out = ''
  for (const ch of text) out += ACCENTS[ch] ?? ch
  return out
}

/** Enough filler, in whole words, to grow `length` characters by EXPANSION. */
function padding(length) {
  const wanted = Math.round(length * EXPANSION)
  if (wanted <= 0) return ''
  let out = ''
  let i = 0
  while (out.length < wanted) {
    out += (out ? ' ' : '') + FILLER[i % FILLER.length]
    i += 1
  }
  return ' ' + out
}

/** `[Àççèñť èđ ъеz]` — accented, padded, and bracketed so truncation shows. */
function pseudo(pattern) {
  const parts = segments(pattern)
  const accentable = parts.reduce((n, p) => n + (p.accent ? p.text.length : 0), 0)
  const body = parts.map((p) => (p.accent ? accent(p.text) : p.text)).join('')
  return '[' + body + padding(accentable) + ']'
}

/** A message is a plain pattern, or variants whose every pattern is one. */
function translate(message) {
  if (typeof message === 'string') return pseudo(message)
  return message.map((variant) => ({
    ...variant,
    match: Object.fromEntries(
      Object.entries(variant.match).map(([key, pattern]) => [key, pseudo(pattern)]),
    ),
  }))
}

const en = JSON.parse(readFileSync(source, 'utf8'))
const out = {}
for (const [key, message] of Object.entries(en)) {
  out[key] = key === '$schema' ? message : translate(message)
}

writeFileSync(target, JSON.stringify(out, null, 2) + '\n')
const count = Object.keys(out).length - ('$schema' in out ? 1 : 0)
console.log(`messages/en-XA.json: ${count} messages`)
