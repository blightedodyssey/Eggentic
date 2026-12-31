// What the panel takes from a skin.
import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const Skin = require('../shell/plugins/borderline.panel/Skin.js')
const dir = new URL('../shell/plugins/borderline.panel/', import.meta.url)
const art = JSON.parse(readFileSync(new URL('../art/cozy/skin.json', import.meta.url), 'utf8'))

const drawings = (n) => Object.fromEntries(Skin.STATES.map((s) => [s, `/s/${n}-${s}.png`]))
const good = () => ({
  format: 1,
  colors: Object.fromEntries(['panel', 'text', 'muted', 'accent', 'edge', 'needs', 'needs_text'].map((k) => [k, '#a1b2c3'])),
  card: { file: '/t/card-1.png', needs_file: '/t/card-needs-1.png', corner: 16 },
  font: { file: '/s/a.otf', size: 11 },
  lines: structuredClone(art.lines),
  creatures: { gloop: drawings('gloop'), daemon: drawings('daemon'), frogram: drawings('frogram') },
})
const parse = (v) => Skin.parse(JSON.stringify(v))

test('a good file is a skin, and anything else is none', () => {
  assert.deepEqual(parse(good()).names, ['daemon', 'frogram', 'gloop'])
  for (const text of ['', '{', 'null', '[]', '7', '{"format":1}']) assert.equal(Skin.parse(text), null, text)
  const bad = [
    (v) => { v.format = 2 }, (v) => { v.colors.needs = 'red' }, (v) => { delete v.colors.text },
    (v) => { v.card.file = 'http://x/y.png' }, (v) => { v.card.file = '/a/../b.png' }, (v) => { v.card.corner = 900 },
    (v) => { v.font.file = '/s/a.exe' }, (v) => { v.font.size = 'big' }, (v) => { v.creatures = {} },
    (v) => { delete v.creatures.gloop.stuck }, (v) => { v.lines.done = [] }, (v) => { delete v.lines },
  ]
  for (const spoil of bad) { const v = good(); spoil(v); assert.equal(parse(v), null, String(spoil)) }
})

test('an agent keeps its creature, and the drawing follows its state', () => {
  const skin = parse(good())
  const name = (id, state) => /\/s\/([a-z]+)-/.exec(Skin.pictureOf(skin, id, state))[1]
  for (const id of ['a/1', 'a/2', 'borderline-x/7', '']) {
    assert.equal(name(id, 'working'), name(id, 'done'))
  }
  assert.ok(new Set(Array.from({ length: 200 }, (_, i) => name(`a/${i}`, 'done'))).size === 3, 'all of them turn up')
  const many = good()
  for (let i = 0; i < 10; i++) many.creatures[`c${i}`] = drawings(`c${i}`)
  const row = new Set([1, 2, 3, 4, 5, 6].map((i) => Skin.pictureOf(parse(many), `borderline-20261231/${i}`, 'done')))
  assert.ok(row.size >= 4, `agents of one window look different: ${row.size}`)
  const more = good()
  more.creatures.patch = drawings('patch')
  for (let i = 0; i < 40; i++) {
    const now = Skin.pictureOf(parse(more), `a/${i}`, 'done')
    assert.ok(now.includes('patch') || now === Skin.pictureOf(skin, `a/${i}`, 'done'), 'one more creature takes nobody else\'s place')
  }
  const state = (observedState, isApproval = false) => Skin.stateOf({ observedState, isApproval })
  assert.deepEqual(['blocked', 'working', 'done', 'idle', 'unknown'].map((s) => state(s)), ['waiting', 'working', 'done', 'asleep', 'asleep'])
  assert.equal(state('working', true), 'waiting', 'an open yes is louder than work')
  assert.equal(Skin.url('/a b/c#d.png'), 'file:///a%20b/c%23d.png')
})

test('what a creature says is one of the skin\'s lines, and nothing for a state nobody knows', () => {
  const skin = parse(good())
  const item = { id: 'a/1', observedState: 'done' }
  assert.ok(art.lines.done.includes(Skin.lineOf(skin, item)))
  assert.equal(Skin.lineOf(skin, item), Skin.lineOf(skin, item))
  assert.equal(Skin.lineOf(skin, { id: 'a/1', observedState: 'unknown' }), '')
  // A creature with lines of its own says those, for the states it has them for.
  const own = good()
  own.creature_lines = Object.fromEntries(Object.keys(own.creatures).map((n) => [n, { done: [`${n} is done.`], working: [] }]))
  const talks = parse(own)
  for (let i = 0; i < 20; i++) {
    const id = `a/${i}`
    assert.equal(Skin.lineOf(talks, { id, observedState: 'done' }), `${/\/s\/([a-z]+)-/.exec(Skin.pictureOf(talks, id, 'done'))[1]} is done.`)
    assert.ok(art.lines.working.includes(Skin.lineOf(talks, { id, observedState: 'working' })))
  }
  assert.equal(Skin.headingSize(skin, 13), 11)
  assert.equal(Skin.headingSize(skin, 20), 22)
})

test('a skinned card is still, and never answers an agent', () => {
  for (const f of ['SkinCard.qml', 'CardSlot.qml', 'SkinSource.qml', 'HeadingText.qml']) {
    const text = readFileSync(new URL(f, dir), 'utf8')
    assert.doesNotMatch(text, /\b(Timer|Animation|Behavior|AnimatedImage|ShaderEffect|Process|Socket)\b/, f)
  }
  const signals = [...readFileSync(new URL('SkinCard.qml', dir), 'utf8').matchAll(/^\s*signal (\w+)/gm)].map((m) => m[1])
  assert.deepEqual(signals, ['picked', 'goRequested'], 'the same two as the plain card')
})
