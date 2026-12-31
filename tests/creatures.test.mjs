// The creatures on windows: who is there, where they stand, who speaks.
import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const Stand = require('../shell/plugins/eggentic.creatures/Stand.js')
const Skin = require('../shell/plugins/borderline.panel/Skin.js')
const DIR = new URL('../shell/plugins/eggentic.creatures/', import.meta.url)

const APP = 'org.omarchy.borderline'
const BAR = 26
const monitor = (more) => ({ id: 0, name: 'one', x: 0, y: 0, width: 1920, height: 1080, scale: 1, transform: 0, reserved: [0, BAR, 0, 0], activeWorkspace: { name: '6' }, specialWorkspace: { name: '' }, focused: true, ...more })
// A tiled window that fills the workspace, as a skin places it.
const TOP = BAR + 36 + Stand.FRAME + Stand.STRIP
const win = (more) => ({ class: 'term', at: [19, TOP], size: [1882, 1080 - TOP - 19], workspace: { name: '6' }, monitor: 0, floating: false, fullscreen: 0, focusHistoryID: 1, mapped: true, hidden: false, grouped: [], ...more })
const agent = (key, observedState, more) => ({ key, id: key, observedState, isApproval: false, ...more })
const cast = (items, lost = false) => Stand.cast(items, lost, Skin.stateOf, Skin.number)
const bottom = (s) => s.y + s.height

test('they stand on Border-line, else on the window used last, else on the floor', () => {
  const left = win({ size: [935, 900], focusHistoryID: 0 })
  const app = win({ class: APP, at: [966, TOP], size: [935, 900] })
  const on = Stand.place([left, app], [monitor()], 3)
  assert.equal(bottom(on), TOP, 'the feet are on the upper edge of the window')
  assert.ok(on.x >= 966 + 935 / 2 && on.x + on.width === 966 + 935, 'on its right half, away from the name')
  assert.equal(on.scale, 3)

  assert.equal(Stand.place([left, { ...app, workspace: { name: '2' } }], [monitor()], 3).x, Math.ceil(19 + 935 / 2))
  const second = win({ at: [966, TOP], size: [935, 900], focusHistoryID: 2 })
  assert.equal(Stand.place([second, left], [monitor()], 3).x, Math.ceil(19 + 935 / 2), 'the order of the list says nothing')

  const floor = Stand.place([win({ workspace: { name: '2' } })], [monitor({ reserved: [0, BAR, 0, 40] })], 3)
  assert.equal(floor.floor, true)
  assert.ok(bottom(floor) < 1080 - 40)
  assert.equal(Stand.place([win()], [monitor()], 0), null, 'nobody to place')
})

test('nothing of the bar is ever covered', () => {
  for (let y = 0; y < 400; y++) {
    for (const floating of [true, false]) {
      const s = Stand.place([win({ at: [100, y], size: [800, 500], floating })], [monitor()], 6)
      if (s) assert.ok(s.y >= BAR && bottom(s) === y, `window at ${y}: ${JSON.stringify(s)}`)
      else assert.ok(y < BAR + Stand.CELL)
    }
  }
  // Bars on the other edges, and a turned monitor in the middle of others.
  const m = monitor({ x: 1920, y: 100, width: 2160, height: 1440, scale: 1.5, transform: 1, reserved: [50, 0, 60, 70] })
  const room = Stand.free(m)
  assert.deepEqual(room, { x: 1970, y: 100, right: 1920 + 960 - 60, bottom: 100 + 1440 - 70 })
  const s = Stand.place([win({ at: [1900, 300], size: [1200, 400], floating: true })], [m], 6)
  assert.ok(s.x >= 50 && s.x + s.width <= 960 - 60)
  assert.equal(s.y, 300 - 100 - 24 * s.scale)
  assert.equal(Stand.place([win({ at: [1980, 1550], size: [300, 300], floating: true })], [m], 1), null, 'below the lower bar')
})

test('on a laptop with a sharp screen they are as big as they get, once the skin has made room', () => {
  const sharp = monitor({ width: 3000, height: 2000, scale: 2, reserved: [0, 30, 0, 0] })
  const app = (y) => win({ class: APP, at: [11, y], size: [1478, 990 - y] })
  const s = Stand.place([app(30 + 36 + Stand.FRAME + Stand.STRIP)], [sharp], 3)
  assert.deepEqual([s.scale, s.y, s.floor], [3, 30, false], 'right below the bar')
  assert.equal(Stand.place([app(67)], [sharp], 3).scale, 1, 'as it was without gaps')
})

test('smaller where there is little room, and nowhere where there is none', () => {
  assert.equal(Stand.place([win({ at: [19, BAR + 40] })], [monitor()], 2).scale, 1)
  assert.equal(Stand.place([win({ at: [19, BAR + 23] })], [monitor()], 2), null)
  // Side by side they want 7 places, and a narrow window has more small ones.
  assert.equal(Stand.place([win({ size: [500, 500] })], [monitor()], 9).scale, 1)
  assert.equal(Stand.place([win({ size: [30, 500] })], [monitor()], 1), null)
})

test('no other window that lies above is covered', () => {
  const app = win({ class: APP })
  const above = win({ at: [1200, 40], size: [300, 300], floating: true, focusHistoryID: 0 })
  const s = Stand.place([app, above], [monitor()], 3)
  assert.ok(s.x >= 1500 + Stand.FRAME || s.x + s.width <= 1200 - Stand.FRAME)
  const all = win({ at: [500, 40], size: [1400, 300], floating: true, focusHistoryID: 0 })
  assert.equal(Stand.place([app, all], [monitor()], 3), null)
  // Two tiled ones, one above the other, with a gap of 12 between the frames.
  const upper = win({ size: [1882, 400] })
  const lower = win({ class: APP, at: [19, TOP + 400 + 2 * Stand.FRAME + 12 + Stand.STRIP], size: [1882, 400] })
  const between = Stand.place([upper, lower], [monitor()], 3)
  assert.equal(between.scale, 2)
  assert.ok(between.y >= TOP + 400 + Stand.FRAME)
  // Over a floating window's own frame and strip, and nothing behind it.
  const loose = win({ class: APP, at: [300, 300], size: [800, 500], floating: true })
  assert.equal(Stand.place([win({ focusHistoryID: 3 }), loose], [monitor()], 3).scale, 1)
  assert.equal(Stand.place([loose], [monitor()], 3).scale, 3)
  assert.equal(Stand.place([win(), { ...loose, csd: true }], [monitor()], 3), null, 'one that draws its own frame has no strip')
  // The mouse can choose a floating window that lies below another one.
  const other = win({ at: [600, 200], size: [900, 500], floating: true, focusHistoryID: 5 })
  assert.equal(Stand.place([loose, other], [monitor()], 3), null)
  // A title of the window's own can be long.
  const named = Stand.place([win({ size: [600, 500], words: 50 })], [monitor()], 1)
  assert.ok(named.x >= 19 + 50 * 7)
  assert.equal(Stand.place([win({ size: [600, 500], words: 90 })], [monitor()], 1), null)
})

test('full screen, a hidden window and a group', () => {
  const app = win({ class: APP })
  assert.equal(Stand.place([{ ...app, fullscreen: 2 }], [monitor()], 3), null)
  assert.equal(Stand.place([app, win({ fullscreen: 2, focusHistoryID: 0 })], [monitor()], 3), null, 'also when it is another window')
  assert.equal(Stand.place([win({ fullscreen: 2 }), win({ workspace: { name: 'special:pad' } })], [monitor({ specialWorkspace: { name: 'special:pad' } })], 3), null)
  assert.ok(Stand.place([app, win({ fullscreen: 2, workspace: { name: '2' } })], [monitor()], 3), 'not on a workspace out of view')
  const wide = Stand.place([app, win({ at: [400, 90], size: [1000, 900], fullscreen: 1, focusHistoryID: 0 })], [monitor()], 3)
  assert.equal(wide.x + wide.width, 1400, 'a maximized window hides the others')
  assert.equal(Stand.place([{ ...app, hidden: true }], [monitor()], 3).floor, true)
  assert.equal(Stand.place([{ ...app, grouped: ['a', 'b'] }], [monitor()], 3), null)
  assert.equal(Stand.place([{}, null, app], [monitor(), {}, null], 3).floor, false, 'what Hyprland has not told yet')
})

test('with two monitors, Border-line wins over the one in use', () => {
  const two = monitor({ id: 1, name: 'two', x: 1920, activeWorkspace: { name: '1' }, focused: false })
  const app = win({ class: APP, monitor: 1, workspace: { name: '1' }, at: [1939, TOP] })
  assert.equal(Stand.place([win(), app], [monitor(), two], 1).screen, 'two')
  assert.equal(Stand.place([win(), { ...app, class: 'x' }], [two, monitor()], 1).screen, 'one')
  assert.equal(Stand.place([win(), { ...app, fullscreen: 2 }], [monitor(), two], 1).screen, 'one', 'Border-line in full screen has no room for them')
})

test('the real state is shown, and a state nobody knows is not acted out', () => {
  const items = [agent('a', 'blocked'), agent('b', 'working'), agent('c', 'done'), agent('d', 'idle'), agent('e', 'unknown'), agent('f', 'idle', { isApproval: true })]
  assert.deepEqual(cast(items).map((c) => c.state), ['waiting', 'working', 'done', 'asleep', 'asleep', 'waiting'])
  assert.deepEqual(cast(items).map((c) => c.grey), [false, false, false, false, true, false])
  assert.ok(cast(items, true).every((c) => c.state === 'asleep' && c.grey), 'the service is gone')
})

test('at most six, those that need the person first, each in its own place', () => {
  const all = cast([agent('a', 'idle'), agent('b', 'done'), agent('c', 'working'), agent('d', 'idle'), agent('e', 'working'), agent('f', 'done'), agent('g', 'idle'), agent('h', 'idle'), agent('i', 'blocked')])
  const keys = (n) => Stand.crew(all, n).shown.map((c) => c.key).join('')
  assert.equal(keys(Stand.wanted(all.length)), 'abcefi')
  assert.equal(Stand.crew(all, 20).more, 3)
  assert.equal(keys(4), 'cei')
  assert.equal(Stand.crew(all, 4).more, 6)
  assert.equal(keys(1), 'i')
  assert.equal(Stand.crew(all, 1).more, 0, 'no place for the sign')
  assert.deepEqual(Stand.crew(all, 0), { shown: [], more: 0 })
  const six = all.slice(0, 6)
  assert.equal(Stand.crew(six, 6).shown.length, 6)
  assert.equal(Stand.crew(six, 6).more, 0)
})

test('each one is an animal of its own: place, side and rhythm', () => {
  const six = cast(['a', 'b', 'c', 'd', 'e', 'f'].map((k) => agent(`borderline-1/${k}`, 'working')))
  const many = cast(Array.from({ length: 40 }, (_, i) => agent(`borderline-1/${i}`, 'working')))
  for (const what of ['gap', 'left', 'late', 'tempo']) assert.ok(new Set(many.map((c) => c.nature[what])).size > (what === 'left' ? 1 : 5), what)
  assert.deepEqual(cast([agent('borderline-1/a', 'idle')])[0].nature, six[0].nature, 'the same tomorrow and in every state')

  const side = 24 * 3
  const wide = Stand.line(six, 0, 900, 3, -1, 0)
  const at = six.map((c) => wide.at[c.key])
  const steps = at.slice(1).map((x, i) => at[i] - x)
  assert.ok(new Set(steps).size > 2, `not all as far apart: ${steps}`)
  // In a full row, with the sign and with a bubble, all stay on the window.
  for (let n = 1; n <= 40; n++) {
    const shown = many.slice(n - 1, n + 5)
    for (const [room, speaks, bubble] of [[side * 7, -1, 0], [side * 7 + 20, -1, 0], [side * 7 + 150, 2, 150], [1500, 5, 150]]) {
      const l = Stand.line(shown, 3, room, 3, speaks < shown.length ? speaks : -1, bubble)
      const x = shown.map((c) => l.at[c.key]).reverse()
      assert.ok(x[0] >= 0 && l.end + side <= room, `${n} ${room}`)
      x.slice(1).forEach((v, i) => assert.ok(v - x[i] >= side - 15 && (v - x[i]) % 1 === 0))
      if (speaks >= 0 && speaks < shown.length) assert.ok((speaks > 0 ? l.at[shown[speaks - 1].key] : l.end) - l.at[shown[speaks].key] >= side + bubble - 15)
    }
  }
})

test('a play ends by itself, and the one that needs the person is not held up', () => {
  const all = cast([agent('a', 'working'), agent('b', 'done'), agent('c', 'idle'), agent('d', 'blocked'), agent('e', 'unknown')])
  for (const c of all) {
    for (const name of Object.keys(Stand.PLAYS)) {
      const frames = Stand.play(name, c)
      assert.ok(frames.length <= 6 && frames.every((f) => f.ms > 0 && f.ms < 5000), name)
      if (name !== 'rise') for (const f of frames) assert.ok(f.down <= 0 && f.down >= -2 && Math.abs(f.over) <= 2)
    }
  }
  const [working, , asleep, waiting, unknown] = all
  assert.equal(Stand.play('change', working)[0].old, false, 'the new state shows first')
  assert.equal(Stand.play('rise', waiting)[0].ms, 1)
  assert.deepEqual(Stand.play('land', waiting), [], 'its sign would be over the bar')
  for (const roll of [0, 0.4, 0.99]) {
    assert.equal(Stand.habit(waiting, roll), '')
    assert.equal(Stand.habit(unknown, roll), '')
    assert.equal(Stand.habit(asleep, roll), 'breath')
    assert.ok(['look', 'hop', 'shuffle'].includes(Stand.habit(working, roll)))
  }
  assert.equal(Stand.turned('waiting', true, 12), false)
  assert.equal(Stand.turned('asleep', true, 0), false, 'its letters would turn too')
})

test('one speaks at a time, and the one that needs the person first', () => {
  const now = cast([agent('a', 'working'), agent('b', 'blocked'), agent('c', 'idle')])
  assert.equal(Stand.speaker({}, now, null).key, 'b')
  const before = Stand.states({}, now)
  assert.equal(Stand.speaker(before, now, null), null, 'nothing new')
  const done = cast([agent('a', 'done'), agent('b', 'blocked'), agent('c', 'idle')])
  assert.equal(Stand.speaker(before, done, now[1]), null, 'does not interrupt')
  assert.equal(Stand.speaker(before, done, null).key, 'a')
  // The service was gone for a while, and nothing has changed since.
  assert.equal(Stand.speaker(Stand.states(before, cast([agent('a', 'working'), agent('b', 'blocked')], true)), now, null), null)
})

test('the plugin asks nothing of anybody: no keys, no clicks, no commands', () => {
  const files = readdirSync(DIR).filter((f) => f.endsWith('.qml')).map((f) => readFileSync(new URL(f, DIR), 'utf8')).join('\n')
  assert.match(files, /mask: Region \{\}/)
  assert.match(files, /WlrKeyboardFocus\.None/)
  // Hyprland can miss a change of the layer, so each surface keeps its own.
  assert.deepEqual([...files.matchAll(/WlrLayershell\.layer: (.*)/g)].map((m) => m[1]).sort(), ['WlrLayer.Bottom', 'WlrLayer.Top'])
  assert.doesNotMatch(files, /MouseArea|TapHandler|Process \{|dispatch|WlrLayer\.Overlay/)
  assert.doesNotMatch(files, /radius: [^0]/)
  // What an agent writes never gets on the screen this way.
  assert.doesNotMatch(files, /summary|\.project|\.agent\b/)
  const { kinds, keepLoaded, entryPoints } = JSON.parse(readFileSync(new URL('manifest.json', DIR), 'utf8'))
  assert.deepEqual([kinds, keepLoaded, entryPoints], [['panel'], true, { panel: 'Creatures.qml' }])
})

test('no property has a name that Qt keeps for itself', () => {
  // Qt then refuses the whole file, and there would be no creature at all.
  const kept = /^(left|right|top|bottom|horizontalCenter|verticalCenter|baseline|parent|data|children|anchors)$/
  for (const f of readdirSync(DIR).filter((f) => f.endsWith('.qml'))) {
    for (const [, name] of readFileSync(new URL(f, DIR), 'utf8').matchAll(/property (?:alias|\w+) (\w+)\s*:/g)) assert.doesNotMatch(name, kept, f)
  }
})

test('no id has the name of a property that QML would take instead', () => {
  // `source.skin` inside a Loader was the Loader's own `source`, so on a real
  // desktop the creatures had no skin and nothing showed.
  const taken = /^(source|item|active|status|parent|data|state|states|visible|enabled|width|height|model|text|color|children|screen|mask|index|layer|focus|clip|scale)$/
  for (const plugin of ['eggentic.creatures', 'eggentic.modes']) {
    const dir = new URL(`../shell/plugins/${plugin}/`, import.meta.url)
    for (const f of readdirSync(dir).filter((f) => f.endsWith('.qml'))) {
      for (const [, id] of readFileSync(new URL(f, dir), 'utf8').matchAll(/(?:^|[{;])\s*id: (\w+)/gm)) assert.doesNotMatch(id, taken, `${plugin}/${f}`)
    }
  }
})

test('a sleeper can turn without its letters', () => {
  // CreatureRow draws the rows with the letters and the rows with the body apart.
  const { inflateSync } = require('node:zlib')
  const art = new URL('../art/', import.meta.url)
  let seen = 0
  for (const skin of readdirSync(art)) {
    let files = [], rows = 0
    try {
      rows = JSON.parse(readFileSync(new URL(`${skin}/skin.json`, art), 'utf8')).sleep_rows || 0
      if (rows) files = readdirSync(new URL(`${skin}/creatures/`, art)).filter((f) => f.endsWith('-asleep.png'))
    } catch {}
    for (const f of files) {
      const { size, solid } = pixels(readFileSync(new URL(`${skin}/creatures/${f}`, art)), inflateSync)
      assert.equal(size, 24)
      const row = (y) => Array.from({ length: 24 }, (_, x) => solid(x, y))
      assert.ok(!row(0).includes(true) && !row(1).includes(true), `${skin}/${f}: the letters have room to float`)
      // Letters are at the right and narrow. Nothing of the body is among them.
      for (let y = 0; y < rows; y++) assert.ok(!row(y).slice(0, 15).includes(true), `${skin}/${f}: row ${y}`)
      // And no letter is among the body.
      assert.ok(row(rows - 1).join() !== row(rows).join() || !row(rows).includes(true), `${skin}/${f}: a letter is cut`)
      seen++
    }
  }
  assert.ok(seen >= 13)
})

// Just enough PNG for eight bits with alpha.
function pixels(png, inflate) {
  const parts = []
  for (let i = 8; i < png.length; i += 12 + png.readUInt32BE(i)) if (png.toString('latin1', i + 4, i + 8) === 'IDAT') parts.push(png.subarray(i + 8, i + 8 + png.readUInt32BE(i)))
  assert.deepEqual([png[24], png[25]], [8, 6], 'eight bits with alpha')
  const size = png.readUInt32BE(16), row = size * 4, raw = inflate(Buffer.concat(parts)), out = Buffer.alloc(row * size)
  for (let y = 0; y < size; y++) {
    for (let i = 0; i < row; i++) {
      const a = i < 4 ? 0 : out[y * row + i - 4], b = y ? out[(y - 1) * row + i] : 0, c = y && i >= 4 ? out[(y - 1) * row + i - 4] : 0
      const p = a + b - c, d = [p - a, p - b, p - c].map(Math.abs)
      const near = d[0] <= d[1] && d[0] <= d[2] ? a : d[1] <= d[2] ? b : c
      out[y * row + i] = raw[y * (row + 1) + 1 + i] + [0, a, b, (a + b) >> 1, near][raw[y * (row + 1)]]
    }
  }
  return { size, solid: (x, y) => out[y * row + x * 4 + 3] > 0 }
}
