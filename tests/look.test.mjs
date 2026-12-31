import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const Look = require('../shell/plugins/borderline.panel/Look.js')

// Background, text, accent and warning (the theme's yellow, which Omarchy calls
// Color.warning) of themes that come with Omarchy, dark and light.
const themes = {
  'tokyo-night': ['#1a1b26', '#a9b1d6', '#7aa2f7', '#e0af68'],
  'catppuccin-latte': ['#eff1f5', '#4c4f69', '#1e66f5', '#df8e1d'],
  everforest: ['#2d353b', '#d3c6aa', '#7fbbb3', '#dbbc7f'],
  miasma: ['#222222', '#c2c2b0', '#78824b', '#b36d43'],
  'flexoki-light': ['#fffcf0', '#100f0f', '#205ea6', '#d0a215'],
  nord: ['#2e3440', '#d8dee9', '#81a1c1', '#ebcb8b'],
  'omac-os-9': ['#dddddd', '#000000', '#333399', '#7a5c00'],
  'omarchy-95': ['#c0c0c0', '#000000', '#000080', '#6b6b00'],
  'omiga-workbench': ['#0055aa', '#ffffff', '#ff8800', '#ffcc66'],
}

test('everything in the panel can be read in dark and light themes', () => {
  for (const [name, colours] of Object.entries(themes)) {
    const [background, text, accent, warning] = colours.map(Look.rgb)
    const popups = { background, text }
    const reads = (what, a, b, least = 4.5) => {
      const got = Look.contrast(Look.rgb(a), Look.rgb(b))
      assert.ok(got >= least, `${name}: ${what} is ${got.toFixed(1)} to 1`)
    }
    const [bg, fg, chosen] = colours
    for (const card of [Look.surface(popups), Look.warningSurface(popups, warning)]) reads('text on a card', fg, card)
    for (const behind of [bg, Look.surface(popups)]) {
      reads('quiet text', Look.quiet(popups), behind)
      reads('a warning', Look.warningText(popups, warning), behind)
    }
    reads('the frame of a warning', Look.warning(popups, warning), bg, 3)
    reads('text on a filled button', Look.on(accent, popups), chosen)
    assert.notEqual(Look.quiet(popups), fg, `${name}: quiet text looks like the rest`)
    reads('a line around a card', Look.line(popups), bg, 1.4)
  }
})

// A warning has the colour of the theme's own warning. Only where that would
// not read is it made darker on a light panel or lighter on a dark one, and
// then only as far as it needs.
test('a warning takes the theme\'s own warning colour', () => {
  const black = Look.rgb('#000000'), white = Look.rgb('#ffffff')
  const seen = new Set()
  for (const [name, [bg, fg, , warn]] of Object.entries(themes)) {
    const popups = { background: Look.rgb(bg), text: Look.rgb(fg) }
    const theme = Look.rgb(warn)
    for (const [what, got, least] of [['frame', Look.warning(popups, theme), 3], ['text', Look.warningText(popups, theme), 4.5]]) {
      const card = Look.rgb(Look.surface(popups))
      const reads = Math.min(Look.contrast(theme, popups.background), Look.contrast(theme, card)) >= least
      if (reads) assert.equal(got, warn.toLowerCase(), `${name}: the ${what} is the theme's warning as it is`)
      // Otherwise it lies between the theme's warning and black or white.
      const end = Look.contrast(black, popups.background) > Look.contrast(white, popups.background) ? black : white
      const c = Look.rgb(got)
      const part = ['r', 'g', 'b'].map((k) => (theme[k] === end[k] ? null : (c[k] - theme[k]) / (end[k] - theme[k]))).filter((p) => p !== null)
      for (const p of part) assert.ok(Math.abs(p - part[0]) < 0.02 && p >= -0.001 && p <= 1, `${name}: the ${what} ${got} is not the theme's ${warn}`)
    }
    seen.add(Look.warning(popups, theme))
  }
  // Themes with other warnings get other warnings.
  assert.ok(seen.size >= 8, [...seen].join(' '))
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
