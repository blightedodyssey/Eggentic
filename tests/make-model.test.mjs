import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const plugin = new URL('../shell/plugins/borderline.panel/', import.meta.url)
const Make = require('../shell/plugins/borderline.panel/MakeModel.js')
const texts = require('../shell/plugins/borderline.panel/i18n/make/en.json')

const digest = 'sha256:' + 'a'.repeat(64)

test('every field of every kind can be read, written and has a name', () => {
  const offer = [{ name: 'read', about: '', reads: true }]
  for (const kind of Make.KINDS) {
    const draft = Make.emptyDraft(kind)
    assert.ok(texts['make.kind.' + kind], kind)
    for (const field of Make.fields(kind, offer)) {
      assert.notEqual(Make.get(draft, field.id), undefined, field.id)
      assert.ok(texts['make.field.' + Make.lastPart(field.id)], field.id)
      const next = Make.set(draft, field.id, 'changed')
      assert.equal(Make.get(next, field.id), 'changed')
      assert.notEqual(Make.get(draft, field.id), 'changed', 'the draft before stays as it was')
      if (field.type === 'rows') {
        for (const column of Make.columns(draft, field.id)) assert.ok(column.label || texts['make.field.' + column.id], column.id)
      }
    }
  }
  assert.equal(Make.emptyDraft('script'), null)
})

test('every text that the panel asks for exists, and none is called Aether', () => {
  const asked = readdirSync(plugin).filter((name) => /^Make.*\.(qml|js)$/.test(name))
    .flatMap((name) => [...readFileSync(new URL(name, plugin), 'utf8').matchAll(/"(make\.[a-z_.]*[a-z_])"/g)])
    .map((match) => match[1])
  assert.ok(asked.length > 40, `only ${asked.length} found`)
  for (const key of asked) assert.ok(texts[key], key)
  // The labels that come from the program.
  const go = ['describe.go', 'review.go'].map((name) => readFileSync(new URL('../internal/maker/' + name, import.meta.url), 'utf8')).join('')
  const facts = [...go.matchAll(/p\.fact\("([a-z_]+)"/g)]
  assert.ok(facts.length > 10)
  for (const [, label] of facts) assert.ok(texts['make.fact.' + label], label)
  for (const action of ['look', 'publish', 'back', 'off']) {
    for (const part of ['review', 'yes', 'done']) assert.ok(texts[`make.${part}.${action}`], part + action)
  }
  assert.doesNotMatch(JSON.stringify(texts), /aether/i)
})

test('what the service leaves out comes back empty', () => {
  const draft = Make.filled({ kind: 'skill', name: 'x', skill: { triggers: null, steps: 'a', examples: { valid: ['b'] } } })
  assert.deepEqual(draft.skill.triggers, [])
  assert.deepEqual(draft.skill.examples, { valid: ['b'], unclear: '', forbidden: '' })
  assert.equal(draft.skill.steps, 'a')
  assert.equal(Make.filled({ kind: 'other' }), null)
})

test('a draft is cleaned when it is sent', () => {
  assert.equal(Make.cleanName('  Wrap up! '), 'wrap-up')
  assert.equal(Make.cleanName('../../etc'), 'etc')
  assert.ok(Make.cleanName('a'.repeat(30) + ' b').length <= 31)
  const view = Make.emptyDraft('view')
  view.view.rows = [{ project: 'forge', agent: 'codex', summary: 'x' }]
  assert.deepEqual(Make.toSend(view).view.rows, [{ project: 'forge', summary: 'x' }])
  assert.deepEqual(Make.fromLines(' a \n\n b'), ['a', 'b'])
})

test('a program and an address are never on show together', () => {
  const draft = Make.emptyDraft('mcp')
  const shown = () => Make.fields('mcp', []).filter((field) => Make.isShown(draft, field)).map((field) => field.id)
  assert.ok(shown().includes('mcp.program') && shown().includes('mcp.url'))
  draft.mcp.program = 'notes'
  assert.ok(!shown().includes('mcp.url'))
  draft.mcp.program = ''
  draft.mcp.url = 'https://tools.example'
  assert.ok(!shown().includes('mcp.program') && !shown().includes('mcp.pass'))
})

test('picks keep the order of the options', () => {
  const options = ['a', 'b', 'c'].map((name) => ({ name }))
  assert.deepEqual(Make.pick(['c'], options, 'a'), ['a', 'c'])
  assert.deepEqual(Make.pick(['a', 'c'], options, 'a'), ['c'])
  assert.equal(Make.nextOf(['x', 'y'], 'y'), 'x')
})

test('a finding goes once its field was changed', () => {
  const tool = { draft: { kind: 'api', name: 'tide', api: { origin: '' } }, findings: [{ field: 'origin', text: 'Give an address.', stops: true }] }
  const draft = Make.filled(tool.draft)
  assert.equal(Make.findingsFor(tool, draft, 'api.origin').length, 1)
  assert.equal(Make.findingsFor(tool, draft, 'api.path').length, 0)
  assert.equal(Make.findingsFor(tool, Make.set(draft, 'api.origin', 'https://a.example'), 'api.origin').length, 0)
  assert.equal(Make.findingsFor(null, draft, 'api.origin').length, 0)
  const other = Make.otherFindings([{ field: 'max_bytes' }, { field: 'origin' }], Make.fields('api', []))
  assert.deepEqual(other, [{ field: 'max_bytes' }])
})

test('only known steps are sent, and a yes only with the digest of a preview', () => {
  assert.deepEqual(JSON.parse(Make.buildRequest(1, 'approve', { digest })), { protocol: Make.PROTOCOL, id: 1, do: 'approve', digest })
  assert.equal(Make.buildRequest(1, 'approve', {}), null)
  assert.equal(Make.buildRequest(1, 'approve', { digest: true }), null)
  assert.equal(Make.buildRequest(1, 'run', { key: 'cli/x' }), null)
  assert.equal(Make.buildRequest(1, 'save', { draft: 'x'.repeat(Make.MAX_REQUEST) }), null)
  assert.ok(Make.buildRequest(2, 'save', { draft: 'a\nb' }).indexOf('\n') === Make.buildRequest(2, 'save', { draft: 'a\nb' }).length - 1, 'one line')
})

test('an answer that can not be read is refused', () => {
  const good = { protocol: Make.PROTOCOL, id: 1, ok: true }
  assert.deepEqual(Make.parseAnswer(JSON.stringify(good)), good)
  for (const bad of ['', 'null', '[]', '{', JSON.stringify({ ...good, protocol: 'x' }), JSON.stringify({ ...good, id: '1' }), JSON.stringify({ ...good, ok: 1 })]) {
    assert.equal(Make.parseAnswer(bad), null, bad)
  }
})

test('a change shows what comes and what goes', () => {
  assert.equal(Make.diffText('a\nb\nc', 'a\nx\nc'), '  a\n- b\n+ x\n  c')
  assert.equal(Make.diffText('', 'a'), '+ a')
  assert.equal(Make.onlyChanged('a\nb\nc', 'a\nx\nc'), '- b\n+ x')
})

test('the state in the list says what counts most', () => {
  assert.equal(Make.itemState({ now: 1, draft: true, changed: 'x' }), 'make.state.changed')
  assert.equal(Make.itemState({ now: 1, draft: true, changed: '' }), 'make.state.used_draft')
  assert.equal(Make.itemState({ now: 0, draft: false, changed: '' }), 'make.state.off')
  for (const state of ['draft', 'used', 'used_draft', 'off', 'changed']) assert.ok(texts['make.state.' + state])
})
