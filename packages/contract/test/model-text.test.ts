import { test } from 'node:test'
import assert from 'node:assert/strict'
import { checkEvent, customEventNames } from '../src/index.js'

const step = { id: 'draft', path: 'draft', kind: 'ai' }
const custom = (name: string, value: Record<string, unknown>): Record<string, unknown> => ({
  type: 'CUSTOM',
  timestamp: 1793714400000,
  runId: 'run_1',
  name,
  value,
})
const text = { step, attemptId: 'draft/1', sequence: 1, text: '{"reply":"Thank' }

void test('FR-48: model.text is a custom event of the contract, with no seq as it is never stored', () => {
  assert.ok(customEventNames.includes('model.text'))
  assert.equal(checkEvent(custom('model.text', text)).ok, true)
})

void test('INV-2: model.text carries only step, attempt id, sequence and text', () => {
  assert.equal(
    checkEvent(custom('model.text', { ...text, headers: { 'x-api-key': 'k' } })).ok,
    false,
  )
  assert.equal(checkEvent(custom('model.text', { ...text, body: '{}' })).ok, false)
  assert.equal(checkEvent(custom('model.text', { ...text, sequence: 0 })).ok, false)
  assert.equal(
    checkEvent(custom('model.text', { step, attemptId: 'draft/1', sequence: 1 })).ok,
    false,
  )
})

void test('budget.stopped has a closed value: who stopped it, the sentence, the spend and the limit', () => {
  const stopped = {
    step,
    reason: 'sara stopped the run at its budget',
    by: 'sara',
    runTotal: { money: { amount: 2, currency: 'EUR' } },
    budget: { money: { amount: 2, currency: 'EUR' } },
  }
  assert.equal(checkEvent({ ...custom('budget.stopped', stopped), seq: 4 }).ok, true)
  assert.equal(
    checkEvent({ ...custom('budget.stopped', { reason: 'x', budget: null }), seq: 4 }).ok,
    true,
  )
  assert.equal(
    checkEvent({ ...custom('budget.stopped', { ...stopped, key: 'k' }), seq: 4 }).ok,
    false,
  )
})
