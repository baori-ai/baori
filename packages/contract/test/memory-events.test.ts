import { test } from 'node:test'
import assert from 'node:assert/strict'
import { checkEvent, customEventNames } from '../src/index.js'

const digest = `hmac-sha256:${'3c'.repeat(32)}`
const step = { id: 'notes', path: 'notes', kind: 'memory' }
const recalled = {
  step,
  memory: 'customer-notes',
  verb: 'recall',
  subjectKind: 'customer',
  subjectDigest: digest,
  fields: ['lastTopic', 'contacts'],
  dataClasses: { lastTopic: 'internal', contacts: 'public' },
  defaults: true,
}
const searched = {
  step: { id: 'policies', path: 'policies', kind: 'knowledge' },
  set: 'policies',
  passages: [
    { id: 'Returns > Worn shoes', version: 'v1', source: 'knowledge/policies/returns.md' },
  ],
}
const event = (name: string, value: Record<string, unknown>): Record<string, unknown> => ({
  type: 'CUSTOM',
  timestamp: 1793714400000,
  runId: 'run_1',
  seq: 1,
  name,
  value,
})

void test('FR-4: the five memory and knowledge events are custom events of the contract', () => {
  const names = ['memory.recalled', 'memory.remembered', 'memory.forgotten']
  for (const name of [...names, 'knowledge.searched', 'knowledge.synced']) {
    assert.ok((customEventNames as readonly string[]).includes(name), name)
  }
  for (const name of names) assert.equal(checkEvent(event(name, recalled)).ok, true, name)
  assert.equal(checkEvent(event('knowledge.searched', searched)).ok, true)
  const synced = { set: 'policies', documents: 5, passages: 17, removed: 0 }
  assert.equal(checkEvent(event('knowledge.synced', synced)).ok, true)
})

void test('FR-4: a memory event refuses a subject id, a field value or a digest that is not keyed', () => {
  assert.equal(checkEvent(event('memory.recalled', { ...recalled, subjectId: 'c-42' })).ok, false)
  assert.equal(checkEvent(event('memory.recalled', { ...recalled, id: 'c-42' })).ok, false)
  const valued = { ...recalled, values: { lastTopic: 'refund' } }
  assert.equal(checkEvent(event('memory.remembered', valued)).ok, false)
  const plain = { ...recalled, subjectDigest: 'c-42' }
  assert.equal(checkEvent(event('memory.recalled', plain)).ok, false)
  const sha = { ...recalled, subjectDigest: `sha256:${'3c'.repeat(32)}` }
  assert.equal(checkEvent(event('memory.recalled', sha)).ok, false)
  assert.equal(checkEvent(event('memory.recalled', { ...recalled, verb: 'update' })).ok, false)
})

void test('FR-4: a search event refuses passage text, the question and a subject id', () => {
  const [passage] = searched.passages
  const withText = { ...searched, passages: [{ ...passage, text: 'Worn shoes can be returned' }] }
  assert.equal(checkEvent(event('knowledge.searched', withText)).ok, false)
  assert.equal(checkEvent(event('knowledge.searched', { ...searched, question: 'q' })).ok, false)
  assert.equal(checkEvent(event('knowledge.searched', { ...searched, subjectId: 'c' })).ok, false)
  const noVersion = { ...searched, passages: [{ id: 'Returns' }] }
  assert.equal(checkEvent(event('knowledge.searched', noVersion)).ok, false)
  assert.equal(checkEvent(event('knowledge.searched', { ...searched, passages: [] })).ok, true)
})

void test('FR-4: a sync event carries counts only, never a title', () => {
  const synced = { set: 'policies', documents: 5, titles: ['Returns'] }
  assert.equal(checkEvent(event('knowledge.synced', synced)).ok, false)
  assert.equal(checkEvent(event('knowledge.synced', { set: 'policies' })).ok, false)
})

void test('AC-56: a sync event with skipped documents and waiting passages carries counts and outcomes only', () => {
  const synced = {
    set: 'policies',
    documents: 5,
    passages: 17,
    possiblyPersonal: 1,
    notRead: 2,
    embedded: 0,
    waiting: 17,
    outcome: 'declined',
    failed: ['drive'],
    cost: { money: { amount: 0, currency: 'USD' } },
  }
  assert.equal(checkEvent(event('knowledge.synced', synced)).ok, true)
  assert.equal(checkEvent(event('knowledge.synced', { ...synced, outcome: 'done' })).ok, false)
  const named = { ...synced, personal: [{ document: 'returns.md', kind: 'email' }] }
  assert.equal(checkEvent(event('knowledge.synced', named)).ok, false)
  assert.equal(checkEvent(event('knowledge.synced', { ...synced, text: 'Worn shoes' })).ok, false)
})

void test('AC-52: a scheduled sync over budget records the waiting passages and the reason as counts', () => {
  const skipped = { set: 'policies', documents: 5, embedded: 3, waiting: 14, outcome: 'synced' }
  assert.equal(checkEvent(event('knowledge.synced', skipped)).ok, true)
  assert.equal(checkEvent(event('knowledge.synced', { ...skipped, waiting: -1 })).ok, false)
})

void test('AC-38: a shaped search event says it was shaped, by which model and at what cost', () => {
  const shaped = {
    ...searched,
    shaped: true,
    shapedBy: 'fake:shape',
    cost: { tokensIn: 400, tokensOut: 60 },
  }
  assert.equal(checkEvent(event('knowledge.searched', shaped)).ok, true)
  assert.equal(checkEvent(event('knowledge.searched', { ...shaped, shaped: 'yes' })).ok, false)
  assert.equal(checkEvent(event('knowledge.searched', { ...shaped, output: 'text' })).ok, false)
})
