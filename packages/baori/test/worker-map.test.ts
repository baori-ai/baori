import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { RunningWorker } from '../src/worker/index.js'
import { context, post, startShop, stated } from './worker-support.js'

let worker: RunningWorker

before(async () => {
  worker = await startShop()
})

after(() => worker.stop())

const map = (path: string, over: object = {}) => post(worker, '/map', { path, context, ...over })

void test('a .with mapping gives its input and what it read', async () => {
  const { json } = await map('lookups.order')
  assert.deepEqual(json, { input: { orderId: 'A-1' }, reads: ['input.orderId'] })
})

void test('a step with no mapping fills its input by name from the plan reads', async () => {
  const { json } = await map('sorted')
  assert.deepEqual(json, { input: { subject: 'Refund' }, reads: ['input.subject'] })
})

void test('a fallback runs its owner mapping', async () => {
  const { json } = await map('throwsRead.backup')
  assert.deepEqual(json, { input: { orderId: 'A-1' }, reads: ['input.orderId'] })
})

void test('an approval gives what it shows', async () => {
  const { json } = await map('ask')
  assert.deepEqual(json, {
    input: { orderId: 'A-1', amount: 140 },
    reads: ['input.orderId', 'input.total'],
  })
})

void test('an approval with no show gives no input', async () => {
  assert.deepEqual((await map('bare')).json, {})
})

void test('a notification gives the reads of its message and no input', async () => {
  assert.deepEqual((await map('told')).json, { reads: ['input.orderId'] })
})

void test('a sub-agent gives its mapped input', async () => {
  const { json } = await map('inner')
  assert.deepEqual(json, { input: { subject: 'Refund' }, reads: ['input.subject'] })
})

void test('a step inside a sub-agent maps on its own context', async () => {
  const inner = { input: { subject: 'Inside' } }
  const { json } = await map('inner.kind', { context: inner })
  assert.deepEqual(json, { input: { subject: 'Inside' }, reads: ['input.subject'] })
})

const partial: readonly [string, string, object][] = [
  ['an object handed out whole', 'handsOutWhole', { all: context.input }],
  ['a spread', 'spreads', context.input],
  ['a walk over a list', 'walksLines', { amounts: [5] }],
  ['an in test', 'tests', { has: false }],
]

for (const [name, path, input] of partial) {
  void test(`${name} makes the reads partial, with a plain copy of the value`, async () => {
    const { json } = await map(path)
    assert.deepEqual(json.input, input)
    assert.equal(json.readsPartial, true)
  })
}

void test('a read by index names the index and stays whole', async () => {
  const { json } = await map('readsLine')
  assert.deepEqual(json, { input: { first: 5 }, reads: ['input.lines.0.amount'] })
})

void test('a mapping reaching the clock is a stated failure that no retry helps', async () => {
  const clock = { ...context, input: { ...context.input, orderId: 'clock' } }
  const failure = stated(await map('payOnce', { context: clock }))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /payOnce reached the clock/)
})

void test('a mapping that throws is a stated failure', async () => {
  const failure = stated(await map('payOnce', { context: { input: { orderId: 'A-1' } } }))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /payOnce threw/)
})

void test('a request naming another agent says which this worker runs', async () => {
  const failure = stated(await map('sorted', { agent: 'other' }))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /runs shop, and the request names other/)
})

void test('an unknown path is a stated failure naming it', async () => {
  const failure = stated(await map('nowhere'))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /no step at nowhere/)
})

void test('no context is a stated failure', async () => {
  const failure = stated(await post(worker, '/map', { path: 'sorted' }))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /has no context/)
})
