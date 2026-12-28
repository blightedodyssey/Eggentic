import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const plugin = '../shell/plugins/borderline.panel/'
const Arrange = require(plugin + 'ArrangeModel.js')
const { sanitizeText } = require(plugin + 'Model.js')
const strings = require(plugin + 'i18n/en.json')

const place = (x, y, w, h) => ({ x, y, w, h })
const win = (id, at, more = {}) => ({
  id, name: id, title: '', place: at, floating: false, pinned: false, fullscreen: false, grouped: false, ...more,
})
const scene = (more = {}) => ({
  space: 1, shown: 1, layout: 'tiling', width: 1920, height: 1050, spaces: [1, 2], undo: false, saved: [],
  windows: [win('left', place(0, 0, 0.5, 1)), win('top', place(0.5, 0, 0.5, 0.5)), win('low', place(0.5, 0.5, 0.5, 0.5))],
  ...more,
})
const preview = (more = {}) => ({
  proposal: 'abc', seconds: 60, change: 'pin', window: 'Terminal', other: '', space: 0, layout: '', after: [], leaving: [],
  missing: [], several: [], brings: [], stays: [], twins: [], by_hand: [], closed: 0, screen_gone: false, wait_for: 0, ...more,
})
const line = (kind, body) => JSON.stringify({ protocol: 'borderline.arrange.v1', kind, ...body })
const parse = (text) => Arrange.parseFrame(text, sanitizeText)

test('only known requests with known fields can be sent', () => {
  assert.equal(Arrange.buildFrame('apply', { proposal: 'x' }), '{"protocol":"borderline.arrange.v1","kind":"apply","proposal":"x"}\n')
  for (const [kind, fields] of [['run', {}], ['close', {}], ['toString', {}], ['apply', { window: 'x' }], ['hello', { space: 1 }]]) {
    assert.equal(Arrange.buildFrame(kind, fields), null, kind)
  }
})

test('answers are read strictly, and their text is cleaned', () => {
  const bad = scene()
  bad.windows[0].name = '<b>x</b>\u202E'
  const ok = parse(line('scene', bad))
  assert.equal(ok.ok, true)
  assert.equal(ok.frame.windows[0].name, '\u2039b\u203Ax\u2039/b\u203A')
  assert.equal(parse(line('preview', preview())).ok, true)
  assert.equal(parse(line('hello_ack', {})).ok, true)

  assert.equal(parse('nonsense').ok, false)
  assert.equal(parse('[]').ok, false)
  assert.equal(parse('null').ok, false)
  assert.equal(parse(line('scene', scene()).replace('arrange.v1', 'ipc.v1')).ok, false)
  assert.equal(parse(line('constructor', {})).ok, false)
  assert.equal(parse(line('scene', { ...scene(), approve: true })).ok, false)
  assert.equal(parse(line('scene', scene({ width: 0 }))).ok, false)
  assert.equal(parse(line('scene', scene({ windows: Array(65).fill(win('a', place(0, 0, 1, 1))) }))).ok, false)
  assert.equal(parse(line('preview', preview({ missing: [1] }))).ok, false)
  assert.equal(parse(line('preview', { ...preview(), after: undefined })).ok, false)
  assert.equal(parse('x'.repeat(65537)).ok, false)
})

test('an arrow key swaps a tile with the one beside it, never across the edge', () => {
  const s = scene()
  assert.deepEqual(Arrange.moveByKey(s, null, 'top', -1, 0), { change: 'swap', window: 'top', other: 'left' })
  assert.deepEqual(Arrange.moveByKey(s, null, 'top', 0, 1), { change: 'swap', window: 'top', other: 'low' })
  assert.equal(Arrange.moveByKey(s, null, 'top', 1, 0), null)
  assert.equal(Arrange.moveByKey(s, null, 'gone', 1, 0), null)
})

test('arrow keys add up for a floating window, also before the draft came', () => {
  const s = scene({ windows: [win('f', place(0.1, 0.1, 0.4, 0.4), { floating: true })] })
  const one = Arrange.moveByKey(s, null, 'f', 1, 0)
  assert.deepEqual(one.place, place(0.15, 0.1, 0.4, 0.4))
  const two = Arrange.moveByKey(s, one, 'f', 1, 0)
  assert.deepEqual(two.place, place(0.2, 0.1, 0.4, 0.4))
  assert.deepEqual(Arrange.moveByKey(s, { ...two, window: 'other' }, 'f', 1, 0), one)
  let far = null
  for (let i = 0; i < 40; i++) far = Arrange.moveByKey(s, far, 'f', 1, 1)
  assert.deepEqual(far.place, place(0.6, 0.6, 0.4, 0.4))
})

test('a drag means swap, place, or nothing', () => {
  const s = scene()
  assert.deepEqual(Arrange.moveByDrag(s, 'left', 0.4, 0.4, 0.75, 0.75), { change: 'swap', window: 'left', other: 'low' })
  assert.equal(Arrange.moveByDrag(s, 'left', 0, 0, 0.25, 0.5), null)
  s.windows[0].floating = true
  assert.deepEqual(Arrange.moveByDrag(s, 'left', 0.9, -0.2, 0.75, 0.75), { change: 'place', window: 'left', place: place(0.5, 0, 0.5, 1) })
  s.windows[1].fullscreen = true
  assert.equal(Arrange.moveByDrag(s, 'top', 0, 0, 0.75, 0.75), null)
})

test('the draft is only a picture', () => {
  const s = scene()
  const after = Arrange.withDraft(s.windows, preview({
    after: [{ id: 'top', place: place(0.6, 0.6, 0.3, 0.3), floating: true, pinned: true }], leaving: ['low'],
  }))
  assert.equal(after[0], s.windows[0])
  assert.equal(after[1].pinned, true)
  assert.equal(after[2].leaving, true)
  assert.equal(s.windows[1].pinned, false)
})

test('Tab goes round, and finds one again when the chosen window closed', () => {
  const w = scene().windows
  assert.deepEqual(['left', 'top', 'low', 'left'].map((id) => Arrange.step(w, id, 1)), ['top', 'low', 'left', 'top'])
  assert.equal(Arrange.step(w, 'left', -1), 'low')
  assert.equal(Arrange.step(w, 'closed', 1), 'left')
  assert.equal(Arrange.step([], '', 1), '')
})

test('spaces to go to, and the key for one layout after the other', () => {
  assert.deepEqual(Arrange.targets(scene({ spaces: [2, 1, 5, 12] })), [1, 2, 3, 5])
  const s = scene({ saved: [{ id: 'a' }, { id: 'b' }] })
  assert.equal(Arrange.nextLayout(s, null), 'a')
  assert.equal(Arrange.nextLayout(s, { change: 'restore', layout: 'a' }), 'b')
  assert.equal(Arrange.nextLayout(s, { change: 'restore', layout: 'b' }), 'a')
  assert.equal(Arrange.nextLayout(scene(), null), '')
})

test('a name with a hole in it stays whole', () => {
  assert.equal(Arrange.fill('%1 and %2 trade places.', ['100%2', 'b']), '100%2 and b trade places.')
})

// A key that has no text would show up as itself.
test('the panel asks for the keyboard after windows were moved for it, and only then', () => {
  assert.equal(Arrange.movedWindows({ change: 'restore', outcome: 'done' }), true)
  assert.equal(Arrange.movedWindows({ change: 'swap', outcome: 'failed' }), true)
  assert.equal(Arrange.movedWindows({ change: 'swap', outcome: 'refused' }), false)
  assert.equal(Arrange.movedWindows({ change: 'save', outcome: 'done' }), false)
  assert.equal(Arrange.movedWindows({ change: 'restore', outcome: 'late' }), false)
})

test('everything that can be said has a text', () => {
  const used = new Set(Arrange.REASONS.map((r) => 'arrange.reason.' + r))
  const add = ([key, args]) => {
    used.add(key)
    const holes = new Set((strings[key] || '').match(/%\d/g))
    assert.ok(holes.size <= args.length, `${key} has more holes than ${args.length}`)
  }
  for (const change of ['swap', 'place', 'tile', 'space', 'pin', 'unpin', 'restore', 'undo']) {
    for (const layout of ['tiling', 'freeform', 'scrolling']) {
      Arrange.draftLines(preview({
        change, layout, screen_gone: true, brings: [{ name: 'a', space: 2 }], missing: ['a'], wait_for: 10, several: ['a'],
        twins: ['a'], stays: ['a'], by_hand: ['a'], closed: 1,
      })).forEach(add)
    }
  }
  for (const outcome of ['done', 'late', 'failed', 'refused']) {
    for (const change of ['save', 'pin']) {
      for (const missing of [[], ['a']]) add(Arrange.resultLine({ outcome, reason: 'locked', change, window: 'a', space: 1, missing }))
    }
  }
  for (const id of ['space-1', 'space-1-before', 'writing']) add(Arrange.layoutLine({ id, name: 'Writing' }))
  const dir = new URL('../shell/plugins/borderline.panel/', import.meta.url)
  for (const file of readdirSync(dir).filter((f) => f.startsWith('Arrange') && !f.endsWith('.js'))) {
    for (const [, key] of readFileSync(new URL(file, dir), 'utf8').matchAll(/"(arrange\.[a-z_.]+)"/g)) used.add(key)
  }
  for (const key of used) assert.equal(typeof strings[key], 'string', key)
  assert.deepEqual(Object.keys(strings).filter((k) => k.startsWith('arrange.') && !used.has(k)), [])
})

// The reasons and changes of the service, and of the panel, are one list.
test('the panel knows every reason the service can give', () => {
  const go = readFileSync(new URL('../internal/arrange/protocol.go', import.meta.url), 'utf8')
  const reasons = [...go.matchAll(/^\treason\w+\s+= "(\w+)"/gm)].map((m) => m[1])
  assert.deepEqual(reasons.toSorted(), Arrange.REASONS.toSorted())
  assert.ok(go.includes(`"${Arrange.PROTOCOL}"`))
})
