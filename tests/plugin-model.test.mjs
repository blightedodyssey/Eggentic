import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const Model = require('../shell/plugins/eggentic.aether/Model.js')

test('sanitizeText neutralizes HTML/img markup injection and strips control chars', () => {
  const hostile = '<img src="https://example.invalid/tracker">\n<b>Click\x00now</b>'
  const out = Model.sanitizeText(hostile, 120)
  assert.ok(!out.includes('<'), 'output must escape opening tag')
  assert.ok(!out.includes('>'), 'output must escape closing tag')
  assert.ok(!out.includes('\n'), 'output must flatten newlines')
  assert.ok(!out.includes('\x00'), 'output must strip control chars')
  assert.ok(out.includes('\u2039img'), 'expected neutralized markup')
})

// "Aether" is Omarchy's theme app. Here the name is only left in ids.
test('nothing on show is called Aether', () => {
  const plugin = '../shell/plugins/eggentic.aether/'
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
  const texts = require('../shell/plugins/eggentic.aether/i18n/en.json')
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
  const dir = new URL('../shell/plugins/eggentic.aether/', import.meta.url)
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
