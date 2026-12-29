import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const Look = require('../shell/plugins/borderline.panel/Look.js')

// Background, text and accent of themes that come with Omarchy, dark and light.
const themes = {
  'tokyo-night': ['#1a1b26', '#a9b1d6', '#7aa2f7'],
  'catppuccin-latte': ['#eff1f5', '#4c4f69', '#1e66f5'],
  everforest: ['#2d353b', '#d3c6aa', '#7fbbb3'],
  miasma: ['#222222', '#c2c2b0', '#78824b'],
  'flexoki-light': ['#fffcf0', '#100f0f', '#205ea6'],
  nord: ['#2e3440', '#d8dee9', '#81a1c1'],
  'omac-os-9': ['#dddddd', '#000000', '#333399'],
  'omarchy-95': ['#c0c0c0', '#000000', '#000080'],
  'omiga-workbench': ['#0055aa', '#ffffff', '#ff8800'],
}

test('everything in the panel can be read in dark and light themes', () => {
  for (const [name, colours] of Object.entries(themes)) {
    const [background, text, accent] = colours.map(Look.rgb)
    const popups = { background, text }
    const reads = (what, a, b, least = 4.5) => {
      const got = Look.contrast(Look.rgb(a), Look.rgb(b))
      assert.ok(got >= least, `${name}: ${what} is ${got.toFixed(1)} to 1`)
    }
    const [bg, fg, chosen] = colours
    for (const card of [Look.surface(popups), Look.orangeSurface(popups)]) reads('text on a card', fg, card)
    for (const behind of [bg, Look.surface(popups)]) {
      reads('quiet text', Look.quiet(popups), behind)
      reads('a warning', Look.orangeText(popups), behind)
    }
    reads('the frame of a warning', Look.orange(popups), bg, 3)
    reads('text on a filled button', Look.on(accent, popups), chosen)
    assert.notEqual(Look.quiet(popups), fg, `${name}: quiet text looks like the rest`)
    reads('a line around a card', Look.line(popups), bg, 1.4)
  }
})

test('a theme never changes what orange means', () => {
  const seen = new Set(Object.values(themes).map(([bg, fg]) => Look.orange({ background: Look.rgb(bg), text: Look.rgb(fg) })))
  assert.deepEqual([...seen].sort(), ['#a04800', '#f4b886'])
})

test('no colour is written into a view', () => {
  const dir = new URL('../shell/plugins/borderline.panel/', import.meta.url)
  for (const file of readdirSync(dir).filter((f) => f.endsWith('.qml'))) {
    assert.doesNotMatch(readFileSync(new URL(file, dir), 'utf8'), /"#[0-9a-f]{3,8}"/i, file)
  }
})

// Qt shows black for a colour from a name that it doesn't know, and only says so
// in its log.
test('every view brings along what it takes its colours from', () => {
  const dir = new URL('../shell/plugins/borderline.panel/', import.meta.url)
  for (const file of readdirSync(dir).filter((f) => f.endsWith('.qml'))) {
    const text = readFileSync(new URL(file, dir), 'utf8')
    const known = new Set([...text.matchAll(/^import .* as (\w+)$/gm)].map((m) => m[1]))
    for (const [, name] of text.matchAll(/\b(Commons|Look|Model|Make|Arrange)\.\w/g)) assert.ok(known.has(name), `${file}: ${name} is not imported`)
    for (const [, name] of text.matchAll(/\bLook\.(\w+)\(/g)) assert.equal(typeof Look[name], 'function', `${file}: Look.${name}`)
  }
})
