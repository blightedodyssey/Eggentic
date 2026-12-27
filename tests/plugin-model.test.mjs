import test from 'node:test'
import assert from 'node:assert/strict'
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
  assert.ok(out.includes('&lt;img'), 'expected escaped markup')
})

test('sanitizeText enforces maximum length with ellipsis', () => {
  const long = 'a'.repeat(300)
  const out = Model.sanitizeText(long, 40)
  assert.ok(out.length <= 40, `expected length <= 40, got ${out.length}`)
  assert.ok(out.endsWith('\u2026'))
})

test('sanitizeItems bounds collection size and never treats blocked as approval', () => {
  const raw = Array.from({ length: 25 }, (_, i) => ({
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

test('canFocusItem enforces informational fallback and stale-queue blocking', () => {
  const [item] = Model.fixtureItems()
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
