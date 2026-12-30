import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { checkEvent, customEventNames, parkReasons } from '../src/index.js'

const step = { id: 'refund', path: 'refund', kind: 'tool' }
const cost = (amount: number) => ({ money: { amount, currency: 'EUR' } })
const event = (name: string, value: Record<string, unknown>): Record<string, unknown> => ({
  type: 'CUSTOM',
  timestamp: 1793714400000,
  runId: 'run_1',
  seq: 1,
  name,
  value,
})
const passes = (value: Record<string, unknown>, name = 'run.parked'): boolean =>
  checkEvent(event(name, value)).ok

const unknownWrite = {
  step,
  reason: 'unknown-write',
  sentence: 'the guard does not know whether refund took effect',
  operationId: 'op_1',
  digest: `sha256:${'5f'.repeat(32)}`,
}
const budget = {
  step,
  reason: 'budget',
  sentence: 'the run reached its money budget',
  envelope: 'run',
  field: 'money',
  runTotal: cost(2),
  budget: cost(2),
  most: cost(10),
}
const without = (value: Record<string, unknown>, field: string): Record<string, unknown> =>
  Object.fromEntries(Object.entries(value).filter(([key]) => key !== field))

void test('AC-53: run.parked is refused with an unknown reason code, no sentence or free text as reason', () => {
  assert.equal(passes(unknownWrite), true)
  assert.equal(passes({ ...unknownWrite, reason: 'bored' }), false)
  assert.equal(passes({ ...unknownWrite, reason: unknownWrite.sentence }), false)
  assert.equal(passes(without(unknownWrite, 'sentence')), false)
  assert.equal(passes({ ...unknownWrite, sentence: '' }), false)
  assert.equal(passes(without(unknownWrite, 'reason')), false)
  assert.equal(passes({ ...unknownWrite, output: {} }), false)
})

void test('AC-53: each reason names what its park needs: the budget its envelope, the unknown write its operation', () => {
  assert.equal(passes(budget), true)
  for (const field of ['envelope', 'field', 'budget']) {
    assert.equal(passes(without(budget, field)), false, field)
  }
  assert.equal(passes(without(unknownWrite, 'operationId')), false)
  assert.equal(
    passes({ step, reason: 'version-unavailable', sentence: 'its version is gone' }),
    true,
  )
})

void test('AC-53: an estimate is a known amount with the items it rests on, or the word unknown with its reason', () => {
  const items = { cost: cost(1.8), itemsFinished: 10, itemsLeft: 90 }
  assert.equal(passes({ ...budget, estimate: items }), true)
  assert.equal(passes({ ...budget, estimate: { cost: cost(0.4) } }), true)
  assert.equal(passes({ ...budget, estimate: 'unknown', estimateUnknown: 'no-total' }), true)
  assert.equal(passes({ ...budget, estimate: 'a lot' }), false)
  assert.equal(passes({ ...budget, estimate: 0 }), false)
  assert.equal(passes({ ...budget, estimate: { ...items, itemsFinished: 0 } }), false)
  assert.equal(passes({ ...budget, estimate: without(items, 'itemsLeft') }), false)
  assert.equal(passes({ ...budget, estimate: 'unknown', estimateUnknown: 'who knows' }), false)
})

void test('AC-53: a finish answer has its own event that names the person and the step', () => {
  const allowed = { step, by: 'sara', envelope: 'run', field: 'money' }
  const name = 'budget.finish_allowed'
  assert.ok((customEventNames as readonly string[]).includes(name))
  assert.equal(passes(allowed, name), true)
  assert.equal(passes(without(allowed, 'by'), name), false)
  assert.equal(passes({ ...allowed, new: 4 }, name), false)
})

void test('AC-53: the exported reasons are the enum of the schema, in its order', () => {
  const schema = JSON.parse(
    readFileSync(new URL('../schema/events.json', import.meta.url), 'utf8'),
  ) as { $defs: { runParked: { properties: { reason: { enum: string[] } } } } }
  assert.deepEqual([...parkReasons], schema.$defs.runParked.properties.reason.enum)
})
