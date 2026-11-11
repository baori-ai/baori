import { test } from 'node:test'
import assert from 'node:assert/strict'
import { checkEvent, customEventNames } from '../src/index.js'

const step = { id: 'search-issues', path: 'search-issues', kind: 'tool' }
const hash = `sha256:${'5f'.repeat(32)}`
const called = {
  step,
  connection: 'tracker',
  tool: 'tracker/search-issues',
  access: 'read',
  outcome: 'executed',
  hash,
  source: 'recorded',
}
const event = (value: Record<string, unknown>): Record<string, unknown> => ({
  type: 'CUSTOM',
  timestamp: 1793714400000,
  runId: 'run_1',
  seq: 1,
  name: 'connector.called',
  value,
})

void test('AC-34: connector.called names the connection, the tool, read or write, the hash and where the answer came from', () => {
  assert.ok(customEventNames.includes('connector.called'))
  for (const source of ['recorded', 'example', 'fake', 'live']) {
    assert.equal(checkEvent(event({ ...called, source })).ok, true, source)
  }
  assert.equal(checkEvent(event({ ...called, source: 'guessed' })).ok, false)
  assert.equal(checkEvent(event({ ...called, hash: 'abc' })).ok, false)
  assert.equal(checkEvent(event({ ...called, access: 'admin' })).ok, false)
})

void test('AC-34: a refusal is the same event with its reason, and needs no hash and no source', () => {
  const reason = 'the tool is not granted'
  const named = { connection: 'tracker', tool: 'tracker/search-issues', access: 'read' }
  const refused = { step, ...named, outcome: 'refused', reason }
  assert.equal(checkEvent(event(refused)).ok, true)
  assert.equal(checkEvent(event({ ...refused, outcome: 'skipped' })).ok, false)
  assert.equal(
    checkEvent(event({ step, connection: 'tracker', outcome: 'refused', reason })).ok,
    false,
  )
})

void test('AC-34: a call that was tried and gave no usable answer is the same event with the outcome failed', () => {
  const { source, ...tried } = called
  assert.equal(checkEvent(event({ ...tried, outcome: 'failed' })).ok, true)
  for (const from of [source, 'live']) {
    assert.equal(checkEvent(event({ ...tried, outcome: 'failed', source: from })).ok, true)
  }
  assert.equal(checkEvent(event({ ...tried, outcome: 'failed', error: 'text' })).ok, false)
})

void test('AC-34: connector.called has a closed value, so no input and no answer can ride on it', () => {
  assert.equal(checkEvent(event({ ...called, input: { token: 'fake-key' } })).ok, false)
  assert.equal(checkEvent(event({ ...called, output: {} })).ok, false)
})
