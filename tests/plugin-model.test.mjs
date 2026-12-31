import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const Model = require('../shell/plugins/borderline.panel/Model.js')

test('sanitizeText neutralizes HTML/img markup injection and strips control chars', () => {
  const hostile = '<img src="https://example.invalid/tracker">\n<b>Click\x00now</b>'
  const out = Model.sanitizeText(hostile, 120)
  assert.ok(!out.includes('<'), 'output must escape opening tag')
  assert.ok(!out.includes('>'), 'output must escape closing tag')
  assert.ok(!out.includes('\n'), 'output must flatten newlines')
  assert.ok(!out.includes('\x00'), 'output must strip control chars')
  assert.ok(out.includes('\u2039img'), 'expected neutralized markup')
})

// "Aether" is Omarchy's theme app.
test('nothing on show is called Aether', () => {
  const plugin = '../shell/plugins/borderline.panel/'
  const texts = JSON.stringify(require(plugin + 'i18n/en.json'))
  const { name, description, barWidget } = require(plugin + 'manifest.json')
  assert.doesNotMatch(texts + name + description + barWidget.displayName + barWidget.description, /aether/i)
})

test('sanitizeText enforces maximum length with ellipsis', () => {
  const long = 'a'.repeat(300)
  const out = Model.sanitizeText(long, 40)
  assert.ok(out.length <= 40, `expected length <= 40, got ${out.length}`)
  assert.ok(out.endsWith('\u2026'))
  assert.equal(Model.sanitizeText('ab\u{1F680}\u{1F680}', 4), 'ab\u2026')
})

test('sanitizeText keeps ordinary signs, also when it runs twice, and drops hidden ones', () => {
  const name = 'R&D "x" 100%'
  assert.equal(Model.sanitizeText(name, 40), name)
  assert.equal(Model.sanitizeText(Model.sanitizeText('a<b & c>', 40), 40), 'a\u2039b & c\u203A')
  assert.equal(Model.sanitizeText('a\u202Eb\u200B\u2066c\u009Bd', 40), 'abc d')
})

test('sanitizeItems bounds collection size and never treats blocked as approval', () => {
  const raw = Array.from({ length: Model.MAX_ITEMS + 5 }, (_, i) => ({
    id: `item-${i}`,
    project: `proj-${i}`,
    agent: '<script>x</script>',
    observedState: 'blocked',
    summary: 'Waiting for human answer',
    source: 'herdr.event',
    trustedStructuredApproval: false,
  }))
  const items = Model.sanitizeItems(raw)
  assert.equal(items.length, Model.MAX_ITEMS)
  assert.equal(items[0].isApproval, false)
  assert.equal(Model.stateLabelKey(items[0]), 'state.blocked_non_approval')
  assert.ok(!items[0].agent.includes('<'))
})

test('stateLabelKey distinguishes trusted structured approval from plain blocked', () => {
  const [trusted] = Model.sanitizeItems([
    {
      id: 'item-approval',
      project: 'proj-alpha',
      agent: 'claude',
      observedState: 'blocked',
      trustedStructuredApproval: true,
    },
  ])
  assert.equal(trusted.isApproval, true)
  assert.equal(Model.stateLabelKey(trusted), 'state.trusted_approval')
})

test('a click that led nowhere always has something to say', () => {
  assert.deepEqual(Model.parseClick('{"went":true,"back":true,"outcome":{}}\n'), { went: true, why: '', back: true })
  assert.deepEqual(Model.parseClick('{"went":false,"why":"busy","back":false}'), { went: false, why: 'busy', back: false })
  for (const text of ['', 'usage', 'null', '[]', '7', '{"went":"true","back":1}']) {
    assert.deepEqual(Model.parseClick(text), { went: false, why: '', back: null }, text)
  }
  const texts = require('../shell/plugins/borderline.panel/i18n/en.json')
  for (const verb of ['show', 'back']) {
    for (const why of ['gone', 'busy', 'nowhere', 'failed', '', 'constructor', undefined]) {
      assert.equal(typeof texts[Model.noticeKey(verb, why)], 'string', `${verb} ${why}`)
    }
  }
  assert.notEqual(Model.noticeKey('back', 'gone'), Model.noticeKey('show', 'gone'))
})

test('canFocusItem enforces informational fallback and stale-queue blocking', () => {
  const [item] = Model.sanitizeItems([{ id: 'item-1', observedState: 'blocked' }])
  assert.equal(Model.canFocusItem(item, false, false), false, 'focus disabled => informational only')
  assert.equal(Model.canFocusItem(item, true, true), false, 'stale queue blocks focus')
  assert.equal(Model.canFocusItem(item, false, true), true, 'fresh queue + enabled allows focus')
})

test('normalizeVerb restricts tabs strictly to Do / Make / Arrange', () => {
  assert.equal(Model.normalizeVerb('do'), 'do')
  assert.equal(Model.normalizeVerb('MAKE'), 'make')
  assert.equal(Model.normalizeVerb('Arrange'), 'arrange')
  assert.equal(Model.normalizeVerb('settings'), 'do')
})

test('buildClientFrame emits read-only borderline.ipc.v1 frames and blocks actions', () => {
  const hello = Model.buildClientFrame('hello')
  assert.equal(hello, '{"protocol":"borderline.ipc.v1","kind":"hello"}\n')
  const snap = Model.buildClientFrame('get_snapshot')
  assert.equal(snap, '{"protocol":"borderline.ipc.v1","kind":"get_snapshot"}\n')
  const watch = Model.buildClientFrame('watch')
  assert.equal(watch, '{"protocol":"borderline.ipc.v1","kind":"watch"}\n')
  assert.equal(Model.buildClientFrame('approve'), null)
  assert.equal(Model.buildClientFrame('consent'), null)
  assert.equal(Model.buildClientFrame('submit'), null)
})

test('parseIpcFrame parses valid hello_ack, queue_snapshot, and error frames', () => {
  const ack = Model.parseIpcFrame('{"protocol":"borderline.ipc.v1","kind":"hello_ack","read_only":true}\n')
  assert.deepEqual(ack, {
    ok: true,
    protocol: 'borderline.ipc.v1',
    kind: 'hello_ack',
    readOnly: true,
  })

  const snapLine = JSON.stringify({
    protocol: 'borderline.ipc.v1',
    kind: 'queue_snapshot',
    epoch: 7,
    stale: false,
    items: [
      {
        id: 'proj-forge/sess-1/pane-1@g2',
        project_id: 'proj-forge',
        agent_name: '<b>claude</b>',
        state: 'blocked',
        summary: 'Waiting on review\n<img src=x>',
        trusted_structured_approval: false,
      },
      {
        id: 'proj-forge/sess-1/pane-2@g1',
        project_id: 'proj-forge',
        agent_name: 'codex',
        state: 'blocked',
        summary: 'Structured permission preview',
        trusted_structured_approval: true,
      },
    ],
  })
  const snap = Model.parseIpcFrame(snapLine + '\n')
  assert.equal(snap.ok, true)
  assert.equal(snap.kind, 'queue_snapshot')
  assert.equal(snap.epoch, 7)
  assert.equal(snap.stale, false)
  assert.equal(snap.items.length, 2)
  assert.equal(snap.items[0].project, 'proj-forge')
  assert.equal(snap.items[0].agent, '\u2039b\u203Aclaude\u2039/b\u203A')
  assert.equal(snap.items[0].isApproval, false)
  assert.equal(snap.items[0].source, 'ipc.snapshot')
  assert.equal(Model.sourceOf('app-20260102-abcd/1.claude.1'), 'app')
  assert.equal(Model.sourceOf('borderline-20260102-abcd-7/1.claude.1'), 'Border-line')
  assert.equal(Model.sourceOf('../x-/<b>'), 'ipc.snapshot')
  assert.equal(Model.stateLabelKey(snap.items[0]), 'state.blocked_non_approval')
  assert.ok(!snap.items[0].summary.includes('<'))
  assert.equal(snap.items[1].isApproval, true)
  assert.equal(Model.stateLabelKey(snap.items[1]), 'state.trusted_approval')

  const errFrame = Model.parseIpcFrame('{"protocol":"borderline.ipc.v1","kind":"error","error":"<bad>\\nframe"}')
  assert.equal(errFrame.ok, true)
  assert.equal(errFrame.kind, 'error')
  assert.equal(errFrame.error, '\u2039bad\u203A frame')
})

test('parseIpcFrame propagates stale flag onto snapshot items', () => {
  const items = Array.from({ length: 20 }, (_, i) => ({
    id: `item-${i}`,
    project_id: 'proj-alpha',
    agent_name: 'claude',
    state: 'working',
    summary: `task ${i}`,
    trusted_structured_approval: false,
  }))
  const res = Model.parseIpcFrame(JSON.stringify({
    protocol: 'borderline.ipc.v1',
    kind: 'queue_snapshot',
    epoch: 2,
    stale: true,
    items,
  }))
  assert.equal(res.ok, true)
  assert.equal(res.stale, true)
  assert.equal(res.items.length, 20)
  assert.equal(res.items[0].stale, true)
  assert.equal(Model.canFocusItem(res.items[0], res.stale, true), false)
})

test('parseIpcFrame rejects oversized, malformed, mismatched, unknown-field, and forged frames', () => {
  assert.equal(Model.parseIpcFrame('').ok, false)
  assert.equal(Model.parseIpcFrame('{not-json').ok, false)
  assert.equal(Model.parseIpcFrame('{"protocol":"borderline.ipc.v2","kind":"hello_ack","read_only":true}').ok, false)
  assert.equal(Model.parseIpcFrame('{"protocol":"borderline.ipc.v1","kind":"hello_ack","read_only":false}').ok, false)
  assert.equal(Model.parseIpcFrame('{"protocol":"borderline.ipc.v1","kind":"approve","id":"x"}').ok, false)
  assert.equal(Model.parseIpcFrame('{"protocol":"borderline.ipc.v1","kind":"consent","grant":"x"}').ok, false)
  assert.equal(Model.parseIpcFrame('{"protocol":"borderline.ipc.v1","kind":"hello_ack","read_only":true,"extra":1}').ok, false)
  assert.equal(Model.parseIpcFrame(JSON.stringify({
    protocol: 'borderline.ipc.v1',
    kind: 'queue_snapshot',
    epoch: 1,
    stale: false,
    items: [{ id: '1', project_id: 'p', agent_name: 'a', state: 'blocked', summary: 's', trusted_structured_approval: false, approve: true }],
  })).ok, false)
  assert.equal(Model.parseIpcFrame(JSON.stringify({
    protocol: 'borderline.ipc.v1',
    kind: 'queue_snapshot',
    epoch: -1,
    stale: false,
    items: [],
  })).ok, false)

  const huge = JSON.stringify({
    protocol: 'borderline.ipc.v1',
    kind: 'error',
    error: 'x'.repeat(Model.IPC_MAX_FRAME_BYTES + 16),
  })
  assert.equal(Model.parseIpcFrame(huge).ok, false)
})

test('countActionable counts blocked and trusted approval items only', () => {
  const items = Model.sanitizeItems([
    { id: '1', observedState: 'blocked', trustedStructuredApproval: false },
    { id: '2', observedState: 'working', trustedStructuredApproval: false },
    { id: '3', observedState: 'idle', trustedStructuredApproval: true },
    { id: '4', observedState: 'done', trustedStructuredApproval: false },
  ])
  assert.equal(Model.countActionable(items), 2)
  assert.equal(Model.countActionable([]), 0)
  assert.equal(Model.countActionable(null), 0)
})

test('firstActionableText describes the first item that needs the person, not the first item', () => {
  const items = Model.sanitizeItems([
    { id: '1', project: 'alpha', agent: 'claude', observedState: 'working', summary: 'still busy' },
    { id: '2', project: 'beta', agent: 'codex', observedState: 'blocked', summary: 'which branch?' },
  ])
  assert.equal(Model.firstActionableText(items), 'beta / codex: which branch?')
  items[1].summary = ''
  assert.equal(Model.firstActionableText(items), 'beta / codex')
  assert.equal(Model.firstActionableText(items.slice(0, 1)), '')
  assert.equal(Model.firstActionableText(null), '')
})

test('parseIpcFrame shows all items, those that need the person first, and counts these', () => {
  const item = (id, state, approval = false) => ({
    id, project_id: 'p', agent_name: 'a', state, summary: id, trusted_structured_approval: approval,
  })
  const parse = (items) => Model.parseIpcFrame(JSON.stringify({
    protocol: 'borderline.ipc.v1', kind: 'queue_snapshot', epoch: 1, stale: false, items,
  }))
  const working = Array.from({ length: 12 }, (_, i) => item(`w${i}`, 'working'))
  const mixed = parse([...working, item('b1', 'blocked'), item('ok', 'idle', true)])
  assert.equal(mixed.actionable, 2)
  assert.equal(mixed.items.length, 14)
  assert.deepEqual(mixed.items.slice(0, 3).map((it) => it.id), ['b1', 'ok', 'w0'])
  assert.equal(parse(Array.from({ length: 20 }, (_, i) => item(`b${i}`, 'blocked'))).actionable, 20)
  // Two with one name both show, and "constructor" is a name like any other.
  const twice = parse([item('a', 'idle'), item('constructor', 'blocked'), item('a', 'blocked')])
  assert.deepEqual([twice.actionable, twice.items.map(x => x.id)], [2, ['constructor', 'a', 'a']])
  assert.equal(new Set(twice.items.map(x => x.key)).size, 3)
  assert.equal(parse([]).items.length, 0)
})

test('"none" is only said after a fresh answer from the service', () => {
  assert.equal(Model.emptyKey('ready', false), 'empty.queue')
  assert.equal(Model.emptyKey('loading', false), 'empty.loading')
  assert.equal(Model.emptyKey('unavailable', true), '')
  assert.equal(Model.emptyKey('ready', true), '')
})

test('bannerKey reports an unreachable service ahead of a stale queue', () => {
  assert.equal(Model.bannerKey('ready', false, 2), '')
  assert.equal(Model.bannerKey('loading', false, 0), '')
  assert.equal(Model.bannerKey('ready', true, 2), 'panel.stale_banner')
  assert.equal(Model.bannerKey('unavailable', true, 0), 'panel.offline')
  assert.equal(Model.bannerKey('unavailable', true, 2), 'panel.offline_outdated')
})

test('every string key the model can return exists, and the plugin ships no sample cards', () => {
  const dir = new URL('../shell/plugins/borderline.panel/', import.meta.url)
  const strings = JSON.parse(readFileSync(new URL('i18n/en.json', dir), 'utf8'))
  for (const service of ['loading', 'ready', 'unavailable']) {
    for (const stale of [false, true]) {
      for (const key of [Model.emptyKey(service, stale), Model.bannerKey(service, stale, 0), Model.bannerKey(service, stale, 1)]) {
        assert.ok(key === '' || strings[key], `missing string ${key}`)
      }
    }
  }
  for (const file of ['BarWidget.qml', 'PanelContent.qml', 'Model.js', 'i18n/en.json']) {
    assert.doesNotMatch(readFileSync(new URL(file, dir), 'utf8'), /fixture|sample/i, file)
  }
})

// The panel as a notification centre run from the keyboard (Notices.js).
const Notices = require('../shell/plugins/borderline.panel/Notices.js')
const Pixels = require('../shell/plugins/borderline.panel/Pixels.js')
const panelDir = new URL('../shell/plugins/borderline.panel/', import.meta.url)
const readView = (f) => readFileSync(new URL(f, panelDir), 'utf8')
const { KEY } = Notices

test('every step of the panel has a key: open is Super+Y, then move, read, dismiss and close', () => {
  const at = (k, mods = 0) => Notices.keyAction(k, mods)
  for (const k of [KEY.DOWN, KEY.J, KEY.TAB]) assert.equal(at(k), 'down')
  for (const k of [KEY.UP, KEY.K, KEY.BACKTAB]) assert.equal(at(k), 'up')
  assert.equal(at(KEY.HOME), 'first')
  assert.equal(at(KEY.END), 'last')
  for (const k of [KEY.RETURN, KEY.ENTER, KEY.SPACE]) assert.equal(at(k), 'read')
  for (const k of [KEY.D, KEY.DELETE, KEY.BACKSPACE]) assert.equal(at(k), 'dismiss')
  assert.equal(at(KEY.U), 'undo')
  for (const k of [KEY.ESCAPE, KEY.Q]) assert.equal(at(k), 'close')
  // Shift+Tab comes as its own key, and Shift on a letter changes nothing.
  assert.equal(at(KEY.J, 0x02000000), 'down')
  const binds = readFileSync(new URL('../shell/hypr/borderline.lua', import.meta.url), 'utf8')
  assert.match(binds, /o\.bind\("SUPER \+ Y", [^\n]*panel = "@PANEL@"/, 'Super+Y opens the panel')
})

test('with Super, Ctrl or Alt held, a key is left to the desktop', () => {
  for (const mod of [Notices.META, Notices.CTRL, Notices.ALT]) {
    for (const k of Object.keys(Notices.KEYMAP)) assert.equal(Notices.keyAction(Number(k), mod), '', `key ${k}`)
  }
})

test('no key and no part of the panel can answer or approve for an agent', () => {
  const actions = new Set(Object.values(Notices.KEYMAP))
  assert.deepEqual([...actions].sort(), ['back', 'close', 'dismiss', 'down', 'first', 'go', 'last', 'read', 'refresh', 'undo', 'up'])
  // Y, N, A and Enter's neighbours do nothing, so a yes can't slip in.
  for (const ch of 'YNA') assert.equal(Notices.keyAction(ch.charCodeAt(0), 0), '')
  for (const f of ['PanelContent.qml', 'NoticeCard.qml', 'KeyHints.qml', 'BarWidget.qml', 'Notices.js']) {
    assert.doesNotMatch(readView(f), /signal\s+\w*(approve|allow|accept|answer|yes|reply)/i, f)
  }
  assert.equal(Model.buildClientFrame('approve'), null)
  assert.equal(Model.buildClientFrame('dismiss'), null, 'dismissing stays in the panel and never reaches the service')
})

test('a plain question never looks like a card that is still working', () => {
  const [question, working, yes, done] = Model.sanitizeItems([
    { id: 'q', observedState: 'blocked' },
    { id: 'w', observedState: 'working' },
    { id: 'y', observedState: 'blocked', trustedStructuredApproval: true },
    { id: 'd', observedState: 'done' }
  ])
  assert.equal(Notices.cardKind(question), 'question')
  assert.equal(Notices.cardKind(working), 'working')
  assert.equal(Notices.cardKind(yes), 'yes')
  assert.equal(Notices.cardKind(done), 'done')
  const icons = [question, working, yes, done].map(Notices.iconOf)
  assert.equal(new Set(icons).size, 4, 'each kind has an icon of its own')
  for (const name of Object.values(Notices.ICON)) assert.ok(Pixels.has(name), name)
  const card = readView('NoticeCard.qml')
  // The question has a bar in the accent and a filled tag; work has neither.
  assert.match(card, /visible: root\.kind === "question"[\s\S]{0,120}color: Commons\.Color\.accent/)
  assert.match(card, /readonly property bool asks: kind === "question" \|\| kind === "yes"/)
  assert.notEqual(Notices.readKey(question), Notices.readKey(working))
})

test('nothing in the notification centre moves by itself', () => {
  for (const f of ['NoticeCard.qml', 'KeyHints.qml']) {
    assert.doesNotMatch(readView(f), /\b(Timer|Animation|Behavior|Canvas|ShaderEffect)\b/, f)
  }
})

test('a dismissed card stays hidden only while it is the same card', () => {
  const frame = (state, summary) => Model.parseIpcFrame(JSON.stringify({
    protocol: Model.IPC_PROTOCOL, kind: 'queue_snapshot', epoch: 1, stale: false,
    items: [
      { id: 'app-a/1', project_id: 'p', agent_name: 'one', state, summary },
      { id: 'app-a/2', project_id: 'p', agent_name: 'two', state: 'working', summary: 'tests' }
    ]
  })).items
  let items = frame('blocked', 'which port?')
  let gone = Notices.dismiss({}, items[0])
  assert.equal(Notices.visible(items, gone).length, 1)
  assert.equal(Notices.hiddenCount(items, gone), 1)
  assert.equal(Model.countActionable(Notices.visible(items, gone)), 0, 'the bar stops counting it')
  // The same card on the next snapshot stays hidden.
  items = frame('blocked', 'which port?')
  gone = Notices.prune(items, gone)
  assert.equal(Notices.hiddenCount(items, gone), 1)
  // A new question from the same agent comes back.
  items = frame('blocked', 'which branch?')
  gone = Notices.prune(items, gone)
  assert.equal(Notices.hiddenCount(items, gone), 0)
  assert.deepEqual(gone, {}, 'the set never keeps marks of cards that are gone')
  // Dismissing leaves the old set as it was, so QML sees a new one.
  const before = {}
  Notices.dismiss(before, items[0])
  assert.deepEqual(before, {})
})

test('the choice moves one card at a time, stops at the ends, and follows its card', () => {
  assert.equal(Notices.moved(3, 0, 'down'), 1)
  assert.equal(Notices.moved(3, 2, 'down'), 2)
  assert.equal(Notices.moved(3, 0, 'up'), 0)
  assert.equal(Notices.moved(3, 1, 'last'), 2)
  assert.equal(Notices.moved(3, 2, 'first'), 0)
  assert.equal(Notices.moved(0, 0, 'down'), -1)
  const items = [{ key: 'a' }, { key: 'b' }, { key: 'c' }]
  assert.equal(Notices.chosenIndex(items, 'c', 0), 2)
  assert.equal(Notices.chosenIndex(items, 'gone', 5), 2, 'a card that went away passes the choice on')
  assert.equal(Notices.chosenIndex([], 'a', 0), -1)
})

test('the hints show only keys that do something now, and all of their words exist', () => {
  const strings = JSON.parse(readView('i18n/en.json'))
  const all = Notices.hints({ count: 3, reading: true, hidden: 1, canGo: true, canGoBack: true })
  assert.deepEqual(all.map((h) => h.keys), ['\u2191\u2193', 'Enter', 'D', 'U', 'G', 'B', 'R', 'Esc'])
  for (const h of all.concat(Notices.hints({ count: 1 }))) assert.ok(strings[h.what], h.what)
  assert.deepEqual(Notices.hints({ count: 0 }).map((h) => h.keys), ['R', 'Esc'])
  for (const state of ['blocked', 'working', 'idle', 'done', 'unknown']) {
    const [item] = Model.sanitizeItems([{ id: 'x', observedState: state }])
    assert.ok(strings[Notices.readKey(item)], state)
  }
  assert.ok(strings['panel.hidden'].one && strings['panel.hidden'].other)
})

test('Make and Arrange are switched off, and their code stays', () => {
  assert.deepEqual(Model.shownVerbs(false), ['do'])
  assert.equal(Model.shownVerb('make', false), 'do')
  assert.equal(Model.shownVerb('arrange', undefined), 'do')
  assert.equal(Model.shownVerb('make', true), 'make')
  assert.deepEqual(Model.shownVerbs(true), Model.VERBS)
  assert.match(readView('BarWidget.qml'), /property bool moreTabs: setting\("moreTabs", false\) === true/)
  for (const f of ['MakeContent.qml', 'MakeLink.qml', 'ArrangePane.qml', 'ArrangeLink.qml']) assert.ok(readView(f).length > 0, f)
})
