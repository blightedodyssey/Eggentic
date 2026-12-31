// The panel's look: square corners, one coding font, pixel icons, and a bar
// label that reads like the rest of the bar.
import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const Pixels = require('../shell/plugins/borderline.panel/Pixels.js')
const Model = require('../shell/plugins/borderline.panel/Model.js')

const dir = new URL('../shell/plugins/borderline.panel/', import.meta.url)
const views = readdirSync(dir).filter((f) => f.endsWith('.qml')).map((f) => [f, readFileSync(new URL(f, dir), 'utf8')])

test('no corner in the panel is round', () => {
  for (const [file, text] of views) {
    for (const [line] of text.matchAll(/^.*\bradius\s*:.*$/gm)) {
      assert.match(line.trim(), /^radius: (0|parent\.radius)$/, `${file}: ${line.trim()}`)
    }
  }
})

test('all text is in the one coding font', () => {
  for (const [file, text] of views) {
    // The one exception: a heading takes the pixel font of a skin that is on.
    if (file === 'HeadingText.qml') {
      assert.match(text, /font\.family: family !== "" \? family : Style\.font\.family/)
      continue
    }
    for (const [line] of text.matchAll(/^.*\bfont\.family\s*:.*$/gm)) {
      assert.equal(line.trim(), 'font.family: Style.font.family', `${file}: ${line.trim()}`)
    }
  }
})

test('every pixel icon is a whole grid of known cells', () => {
  const names = Object.keys(Pixels.ICONS)
  assert.ok(names.length >= 5)
  for (const name of names) {
    const rows = Pixels.rows(name)
    assert.ok(rows.length > 0 && rows.length <= 16, name)
    for (const row of rows) {
      assert.equal(row.length, rows[0].length, `${name}: rows of different lengths`)
      assert.match(row, /^[.#+]+$/, `${name}: ${row}`)
    }
    assert.ok(Pixels.cells(name).length > 0, `${name} is empty`)
    // The grid has no empty edge, so it lines up with the text beside it.
    assert.ok(rows[0].includes('#') || rows[0].includes('+'), `${name}: empty first row`)
  }
  assert.deepEqual(Pixels.cells('nothing'), [])
})

test('cells are whole pixels, and never more than fit', () => {
  assert.equal(Pixels.cellSize('egg', 12), 1)
  assert.equal(Pixels.cellSize('egg', 18), 2)
  assert.equal(Pixels.cellSize('do', 4), 1)
  for (const room of [7, 12, 13.5, 24, 31]) {
    const cell = Pixels.cellSize('arrange', room)
    assert.ok(Number.isInteger(cell) && cell >= 1)
    assert.ok(cell === 1 || cell * Pixels.height('arrange') <= room)
  }
})

test('every icon a view asks for is drawn, a tab\'s too', () => {
  for (const verb of Model.VERBS) assert.ok(Pixels.has(verb), verb)
  let named = 0
  for (const [file, text] of views) {
    for (const [, name] of text.matchAll(/PixelIcon\s*\{[^{}]*?\bname:\s*"([^"]+)"/gs)) {
      assert.ok(Pixels.has(name), `${file}: ${name}`)
      named++
    }
  }
  assert.ok(named >= 2, 'the bar\'s egg and the warning are named')
})

test('an icon never moves by itself', () => {
  const icon = readFileSync(new URL('PixelIcon.qml', dir), 'utf8')
  assert.doesNotMatch(icon, /\b(Timer|Animation|Behavior|Canvas|ShaderEffect)\b/)
})

test('the label on the bar is never dimmed, and needs no dot', () => {
  const bar = readFileSync(new URL('BarWidget.qml', dir), 'utf8')
  assert.doesNotMatch(bar, /\bdimmed\s*:/)
  assert.doesNotMatch(bar, /\\u2022|•/)
  assert.match(bar, /PixelIcon\s*\{\s*id: mark\s*name: "egg"/)
})
