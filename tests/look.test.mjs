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
      reads('a warning', Look.orange(popups), behind)
    }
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
