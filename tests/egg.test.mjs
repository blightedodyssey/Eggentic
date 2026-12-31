// The egg in the bar: thirteen creatures drawn ahead of time, a short hatch once a
// login, well after the desktop is up, and nothing that keeps moving.
import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const Creatures = require('../shell/plugins/borderline.panel/Creatures.js')
const Pixels = require('../shell/plugins/borderline.panel/Pixels.js')

const dir = new URL('../shell/plugins/borderline.panel/', import.meta.url)
const hatchling = readFileSync(new URL('Hatchling.qml', dir), 'utf8')
const bar = readFileSync(new URL('BarWidget.qml', dir), 'utf8')

test('thirteen creatures, each a whole grid in the two colours', () => {
  assert.equal(Creatures.CREATURES.length, 13)
  const names = Creatures.CREATURES.map((c) => c.name)
  assert.equal(new Set(names).size, 13)
  for (const c of Creatures.CREATURES) {
    assert.equal(c.rows.length, 9, c.name)
    for (const row of c.rows) {
      assert.equal(row.length, c.rows[0].length, c.name)
      assert.match(row, /^[.#+]+$/, c.name)
    }
    const cells = Creatures.cells(c.rows)
    assert.ok(cells.some((x) => x.second) && cells.some((x) => !x.second), `${c.name} wears both colours`)
  }
})

test('the twelve keep their order and the dog comes last, so the egg can hatch it', () => {
  assert.deepEqual(Creatures.CREATURES.map((c) => c.name), ['Bytebat', 'Kernel Kit', 'Debuggle', 'Squidlet', 'Gloop',
    'Hoot Loop', 'Daemon', 'Frogram', 'Bitbot', 'Forkfox', 'Rubber Duck', 'Dragling', 'Patch'])
  assert.ok(Creatures.has('Patch'))
  assert.equal(Creatures.width(Creatures.rows('Patch')), 10)
  const now = 1_800_000_000_000
  assert.equal(Creatures.parseToday(JSON.stringify({ name: 'Patch', at: now }), now).ok, true)
})

test('Squidlet is shown as Inky and keeps its id', () => {
  assert.equal(Creatures.label('Squidlet'), 'Inky')
  assert.equal(Creatures.has('Inky'), false)
  const now = 1_800_000_000_000
  assert.equal(Creatures.parseToday(JSON.stringify({ name: 'Squidlet', at: now }), now).name, 'Squidlet')
  for (const c of Creatures.CREATURES) if (c.name !== 'Squidlet') assert.equal(Creatures.label(c.name), c.name)
})

test('the hatch starts from the bar\'s own egg', () => {
  assert.equal(Creatures.FRAMES.length, 3)
  assert.deepEqual(Creatures.frame(0), Pixels.rows('egg'))
  assert.deepEqual(Creatures.frame(3), [])
  for (const f of Creatures.FRAMES) assert.equal(f.length, 9)
})

test('cells are whole pixels and fit the bar', () => {
  const kit = Creatures.rows('Kernel Kit')
  assert.equal(Creatures.cellSize(kit, 12), 1)
  assert.equal(Creatures.cellSize(kit, 18), 2)
  assert.equal(Creatures.cellSize([], 18), 1)
  assert.equal(Creatures.width(kit), 10)
})

test('only one line of JSON with a known creature is an answer', () => {
  const now = 1_800_000_000_000
  const line = (o) => JSON.stringify(o) + '\n'
  assert.deepEqual(Creatures.parseToday(line({ name: 'Gloop', at: now - 1000 }), now), { ok: true, name: 'Gloop', fresh: true })
  assert.deepEqual(Creatures.parseToday(line({ name: 'Gloop', at: now - 3_600_000 }), now), { ok: true, name: 'Gloop', fresh: false })
  for (const text of ['', 'eggentic-egg: no runtime folder', line({ name: 'Nobody', at: now }), line({ name: 'Gloop' }), 'null', '[1]']) {
    assert.equal(Creatures.parseToday(text, now).ok, false, text)
  }
})

test('it asks once, after the desktop is up, and never again', () => {
  const delay = Number(/property int delay:\s*(\d+)/.exec(hatchling)[1])
  assert.ok(delay >= 3000, `asks ${delay} ms after the bar is up`)
  assert.match(hatchling, /running: root\.live && !root\.asked/)
  assert.match(hatchling, /root\.asked = true/)
  assert.equal((hatchling.match(/\bProcess\s*\{/g) || []).length, 1)
  assert.match(hatchling, /"\/\.local\/bin\/eggentic-egg", "today"/)
})

test('the hatch is three frames and then nothing moves', () => {
  assert.doesNotMatch(hatchling, /\b(Animation|Behavior|Canvas|ShaderEffect|FrameAnimation|AnimatedSprite)\b/)
  // The one repeating timer runs only while a frame of the hatch is on show.
  assert.equal((hatchling.match(/repeat:\s*true/g) || []).length, 1)
  assert.match(hatchling, /repeat: true\s*\n\s*running: root\.frame >= 0\n/)
  assert.match(hatchling, /root\.frame = -1/)
  assert.ok(Creatures.FRAME_MS * Creatures.FRAMES.length <= 1000, 'the hatch takes a second at most')
})

test('the bar\'s egg hatches, and still opens the panel', () => {
  assert.match(bar, /Hatchling\s*\{[^{}]*live: root\.bar !== null/s)
  assert.match(bar, /opacity: hatchling\.showing \? 0 : 1/)
  assert.doesNotMatch(hatchling, /MouseArea/)
})
