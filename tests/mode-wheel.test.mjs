import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, mkdtempSync, writeFileSync, existsSync, rmSync } from 'node:fs'
import { execFileSync, spawnSync } from 'node:child_process'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const Modes = require('../shell/plugins/eggentic.modes/Modes.js')
const Wheel = require('../shell/plugins/eggentic.modes/Wheel.js')
const DIR = new URL('../shell/plugins/eggentic.modes/', import.meta.url).pathname
const SCRIPT = join(DIR, 'mode.sh')

const letters = Modes.MODES.map(Modes.letter)
const ids = Modes.MODES.map((m) => m.id)
const names = (i) => Modes.MODES[i].name

// Presses keys one by one from the cursor, as the wheel does, and stops at
// the first pick or close.
function walk(cursor, keys) {
  for (const k of keys) {
    const [name, ch] = k.length === 1 ? ['letter', k] : [k]
    const next = Wheel.press(cursor, letters, name, ch)
    cursor = next.cursor
    if (next.action) return { cursor, action: next.action }
  }
  return { cursor, action: '' }
}

test('the stand-in list has the 14 modes in their four groups, in order', () => {
  assert.deepEqual(Modes.MODES.map((m) => m.name), [
    'Snowball', 'Grill', 'Blueprint', 'Heist', 'Showdown', 'Bottleneck', 'Passport',
    'HTML anything', 'Detective', 'Sabotage', 'Night shift', 'Teach', 'Broke', 'S.W.A.T.',
  ])
  assert.deepEqual(Modes.MODES.map((m) => m.group), [
    ...Array(4).fill('THINK'), ...Array(4).fill('BUILD'), ...Array(2).fill('FIX'), ...Array(4).fill('ANY TIME'),
  ])
  assert.equal(new Set(ids).size, 14)
  for (const id of ids) assert.match(id, /^[a-z][a-z-]{0,31}$/, `${id} is a name mode.sh takes`)
})

test('every mode has a creature of its own, 8 by 8, drawn with both colours', () => {
  const seen = new Set()
  for (const m of Modes.MODES) {
    assert.equal(m.creature.length, 8, m.name)
    for (const row of m.creature) assert.match(row, /^[.#+]{8}$/, `${m.name}: ${row}`)
    const cells = Modes.cells(m.creature)
    assert.ok(cells.some((c) => c.second) && cells.some((c) => !c.second), `${m.name} uses both colours`)
    const key = m.creature.join('')
    assert.ok(!seen.has(key), `${m.name} looks like another mode`)
    seen.add(key)
  }
})

test('the key opens the wheel on the first mode when none is on', () => {
  assert.deepEqual(Wheel.start('', 14), { action: 'show', cursor: 0 })
  assert.deepEqual(Wheel.start('', 0), { action: 'show', cursor: -1 })
})

test('the same key leaves the mode that is on, and shows no wheel', () => {
  assert.deepEqual(Wheel.start('grill', 14), { action: 'leave', cursor: -1 })
})

test('only a known mode on the first line of the state file counts as on', () => {
  assert.equal(Wheel.current('heist\n', ids), 'heist')
  assert.equal(Wheel.current('  swat  \nsnowball', ids), 'swat')
  assert.equal(Wheel.current('', ids), '')
  assert.equal(Wheel.current(undefined, ids), '')
  assert.equal(Wheel.current('not-a-mode', ids), '')
  assert.equal(Wheel.current('\nheist', ids), '')
})

test('arrows go round the ring both ways', () => {
  assert.equal(names(walk(0, ['next']).cursor), 'Grill')
  assert.equal(names(walk(0, ['prev']).cursor), 'S.W.A.T.')
  assert.equal(names(walk(13, ['next']).cursor), 'Snowball')
  assert.equal(walk(5, ['next', 'next', 'prev']).cursor, 6)
  assert.equal(walk(0, Array(14).fill('next')).cursor, 0)
})

test('a letter goes to the next mode that starts with it, and again to the one after', () => {
  assert.equal(names(walk(0, ['d']).cursor), 'Detective')
  assert.equal(names(walk(0, ['D']).cursor), 'Detective')
  const s = ['s', 's', 's', 's'].map((_, i, a) => names(walk(0, a.slice(0, i + 1)).cursor))
  assert.deepEqual(s, ['Showdown', 'Sabotage', 'S.W.A.T.', 'Snowball'])
  assert.equal(names(walk(0, ['h', 'h']).cursor), 'HTML anything')
  assert.equal(names(walk(0, ['n']).cursor), 'Night shift')
})

test('a letter no mode starts with leaves the cursor where it is', () => {
  for (const ch of ['e', 'q', 'z', 'x']) assert.equal(walk(4, [ch]).cursor, 4)
})

test('Enter picks the mode under the cursor, Escape closes without one', () => {
  assert.deepEqual(walk(0, ['b', 'b', 'enter']), { cursor: Modes.indexOf('bottleneck'), action: 'pick' })
  assert.deepEqual(walk(0, ['t', 'escape', 'next']), { cursor: Modes.indexOf('teach'), action: 'close' })
  assert.deepEqual(Wheel.press(-1, [], 'escape'), { cursor: -1, action: 'close' })
})

test('other keys and odd input do nothing', () => {
  assert.deepEqual(Wheel.press(3, letters, 'tab'), { cursor: 3, action: '' })
  assert.deepEqual(Wheel.press(3, letters, 'letter', 'ab'), { cursor: 3, action: '' })
  assert.deepEqual(Wheel.press(3, letters, 'letter'), { cursor: 3, action: '' })
  assert.deepEqual(Wheel.press(99, letters, 'enter'), { cursor: 0, action: 'pick' })
  assert.deepEqual(Wheel.press(0, [], 'enter'), { cursor: -1, action: '' })
})

test('the tiles sit round a ring, the first at the top, clockwise', () => {
  const top = Modes.place(0, 14)
  assert.ok(Math.abs(top.x) < 1e-9 && Math.abs(top.y + 1) < 1e-9)
  assert.ok(Modes.place(1, 14).x > 0, 'the second is to the right')
  for (let i = 0; i < 14; i++) {
    const p = Modes.place(i, 14)
    assert.ok(Math.abs(Math.hypot(p.x, p.y) - 1) < 1e-9)
  }
})

const run = (state, ...args) => spawnSync('bash', [SCRIPT, ...args], {
  encoding: 'utf8', env: { ...process.env, XDG_STATE_HOME: state },
})

test('mode.sh keeps one mode on at a time and leaves it again', () => {
  const state = mkdtempSync(join(tmpdir(), 'wheel-'))
  try {
    assert.equal(run(state, 'get').stdout, '')
    assert.equal(run(state, 'on', 'heist').status, 0)
    assert.equal(run(state, 'get').stdout, 'heist\n')
    assert.equal(run(state, 'on', 'night-shift').status, 0)
    assert.equal(readFileSync(join(state, 'eggentic/mode'), 'utf8'), 'night-shift\n')
    assert.equal(Wheel.current(readFileSync(join(state, 'eggentic/mode'), 'utf8'), ids), 'night-shift')
    assert.equal(run(state, 'off').status, 0)
    assert.equal(run(state, 'get').stdout, '')
    assert.equal(run(state, 'off').status, 0, 'leaving with none on is fine')
    assert.ok(!existsSync(join(state, 'eggentic/mode.new')))
  } finally {
    rmSync(state, { recursive: true, force: true })
  }
})

test('mode.sh refuses odd names and words, and changes nothing then', () => {
  const state = mkdtempSync(join(tmpdir(), 'wheel-'))
  try {
    run(state, 'on', 'grill')
    for (const bad of [['on'], ['on', '../x'], ['on', 'Grill'], ['on', 'a b'], ['nope'], [], ['desktop', 'maybe']]) {
      const r = run(state, ...bad)
      assert.notEqual(r.status, 0, bad.join(' '))
      assert.match(r.stderr, /Nothing was changed/)
    }
    assert.equal(run(state, 'get').stdout, 'grill\n')
  } finally {
    rmSync(state, { recursive: true, force: true })
  }
})

test('the desktop part of a mode has a switch, on until it is turned off', () => {
  const state = mkdtempSync(join(tmpdir(), 'wheel-'))
  try {
    assert.equal(run(state, 'desktop').stdout, 'on\n')
    assert.equal(run(state, 'desktop', 'off').status, 0)
    assert.equal(run(state, 'desktop').stdout, 'off\n')
    assert.equal(run(state, 'on', 'teach').status, 0, 'a mode still goes on with the desktop part off')
    assert.equal(run(state, 'desktop', 'on').status, 0)
    assert.equal(run(state, 'desktop').stdout, 'on\n')
  } finally {
    rmSync(state, { recursive: true, force: true })
  }
})

test('a mode dresses the desktop through eggentic-theme, and works without it', () => {
  const state = mkdtempSync(join(tmpdir(), 'wheel-'))
  try {
    const log = join(state, 'log')
    writeFileSync(join(state, 'eggentic-theme'), `#!/bin/sh\necho "$@" >>${log}\n[ "$3" != broke ]\n`, { mode: 0o755 })
    const go = (...args) => spawnSync('bash', [SCRIPT, ...args], {
      encoding: 'utf8', env: { ...process.env, XDG_STATE_HOME: state, PATH: `${state}:${process.env.PATH}` },
    })
    const said = () => { const t = existsSync(log) ? readFileSync(log, 'utf8') : ''; rmSync(log, { force: true }); return t }
    go('off')
    assert.equal(said(), '', 'no mode was on, so the desktop stays')
    go('on', 'grill')
    go('on', 'heist')
    assert.equal(said(), 'skin mode grill\nskin mode heist\n', 'never through off in between')
    go('desktop', 'off')
    assert.equal(said(), 'skin mode off\n')
    go('on', 'grill')
    go('off')
    assert.equal(said(), '', 'the desktop part is switched off')
    go('on', 'teach')
    go('desktop', 'on')
    go('off')
    assert.equal(said(), 'skin mode teach\nskin mode off\n')
    const r = go('on', 'broke')
    assert.equal(r.status, 0, 'a look that fails never fails the mode')
    assert.match(r.stderr, /did not change its look/)
    assert.equal(go('get').stdout, 'broke\n')
  } finally {
    rmSync(state, { recursive: true, force: true })
  }
})

test('the wheel is still: no timer, animation or watching, and only square corners', () => {
  const qml = ['Wheel.qml', 'PixelArt.qml'].map((f) => readFileSync(join(DIR, f), 'utf8')).join('\n')
  for (const word of ['Timer', 'Animation', 'Behavior', 'watchChanges: true', 'running: true', 'repeat: true'])
    assert.ok(!qml.includes(word), `the wheel has ${word}`)
  for (const m of qml.matchAll(/radius:\s*([^\n]+)/g)) assert.equal(m[1].trim(), '0', `a corner is ${m[1]}`)
  assert.ok(!/BorderSurface|CornerRectangle/.test(qml), 'the shell\'s rounded surfaces stay out')
})

// Super+E was free in Omarchy's own bindings when this was written: quattro,
// read on 2026-12-31 from default/hypr/bindings, binds Super with A, C, D, F,
// G, H, I, J, K, L, M, O, Q, S, T, U, V, W and X. CI has no Omarchy, so that
// can't be tested here; fit-desktop.sh refuses on a computer where Super+E is
// taken.
test('Super+E opens the wheel, and borderline.lua binds no key twice', () => {
  const lua = readFileSync(new URL('../shell/hypr/borderline.lua', import.meta.url), 'utf8')
  assert.match(lua, /o\.bind\("SUPER \+ E", "[^"]+", \{ panel = "eggentic\.modes" \}\)/)
  const keys = [...lua.matchAll(/o\.bind\("([^"]+)"/g)].map((m) => m[1])
  assert.equal(new Set(keys).size, keys.length, 'no key is bound twice here')
  const manifest = JSON.parse(readFileSync(join(DIR, 'manifest.json'), 'utf8'))
  assert.equal(manifest.id, 'eggentic.modes')
  assert.deepEqual(manifest.kinds, ['overlay'])
  assert.equal(manifest.entryPoints.overlay, 'Wheel.qml')
})

test('the wheel hands each key to Wheel.js under the name Wheel.js knows', () => {
  const qml = readFileSync(join(DIR, 'Wheel.qml'), 'utf8')
  const wants = {
    escape: ['Qt.Key_Escape'], prev: ['Qt.Key_Left', 'Qt.Key_Up'],
    next: ['Qt.Key_Right', 'Qt.Key_Down'], enter: ['Qt.Key_Return', 'Qt.Key_Enter'],
  }
  for (const [name, qtKeys] of Object.entries(wants)) {
    const line = qml.split('\n').find((l) => l.includes(`root.key("${name}")`))
    assert.ok(line, `no key gives ${name}`)
    for (const k of qtKeys) assert.ok(line.includes(k), `${k} doesn't give ${name}`)
  }
  assert.match(qml, /\/\^\[A-Za-z\]\$\/\.test\(event\.text \|\| ""\)\) root\.key\("letter", event\.text\)/)
  assert.match(qml, /root\.run\(\["on", root\.chosen\.id\]\)/)
  assert.match(qml, /root\.run\(\["off"\]\)/)
})
