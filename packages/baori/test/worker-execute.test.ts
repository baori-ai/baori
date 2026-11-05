import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { RunningWorker } from '../src/worker/index.js'
import { context, post, startShop, stated } from './worker-support.js'

let worker: RunningWorker

before(async () => {
  worker = await startShop()
})

after(() => worker.stop())

const execute = (path: string, input: unknown = {}, over: object = {}) =>
  post(worker, '/execute', { path, input, context, attempt: 1, ...over })

void test('a read tool returns the value its schema gives back', async () => {
  const { json } = await execute('lookups.order', { orderId: 'A-1' })
  assert.deepEqual(json, { output: { total: 140 } })
})

void test('a read tool that throws is a stated failure another try may help', async () => {
  const failure = stated(await execute('throwsRead', { orderId: 'A-1' }))
  assert.equal(failure.retryable, true)
  assert.match(failure.message, /ThrowsRead threw: the shop is shut/)
})

void test('a read tool with invalid output is a stated failure no try helps', async () => {
  const failure = stated(await execute('badOutputRead'))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /BadOutputRead returned an output its schema refuses/)
})

void test('a tool returning undefined found nothing and is not validated', async () => {
  const raw = await execute('lookups.findsNothing')
  assert.equal(raw.status, 200)
  assert.deepEqual(raw.json, {})
})

void test('a tool returning null is validated like any value', async () => {
  const failure = stated(await execute('givesNull'))
  assert.equal(failure.retryable, false)
})

void test('an invalid input is stated on a read, since no body ran', async () => {
  const failure = stated(await execute('lookups.order', { orderId: 7 }))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /FindOrder was given an input its schema refuses/)
})

void test('an invalid input is stated on a write too, since no body ran', async () => {
  const failure = stated(await execute('payOnce', { amount: 'x' }, { operationId: 'op' }))
  assert.equal(failure.retryable, false)
})

void test('a write that throws is an empty 500 and no failure the fallback could read', async () => {
  const raw = await execute('throwsWrite')
  assert.equal(raw.status, 500)
  assert.equal(raw.text, '')
})

void test('a write with invalid output is an empty 500', async () => {
  const raw = await execute('badOutputWrite')
  assert.equal(raw.status, 500)
  assert.equal(raw.text, '')
})

void test('a write denied by the boundary is stated, on fakes', async () => {
  const failure = stated(await execute('deniedWrite', { what: 'connect' }))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /DeniedWrite was denied \(ERR_ACCESS_DENIED\)/)
})

void test('a retried write sees its operation id and attempt, and takes effect once', async () => {
  const sent = { operationId: 'op-once' }
  const first = await execute('payOnce', { amount: 5 }, { ...sent, attempt: 1 })
  const second = await execute('payOnce', { amount: 5 }, { ...sent, attempt: 2 })
  assert.deepEqual(first.json.output, { effects: 1, operationId: 'op-once', attempt: 1 })
  assert.deepEqual(second.json.output, { effects: 1, operationId: 'op-once', attempt: 2 })
})

void test('an answer that is no JSON is no usable answer', async () => {
  const raw = await execute('givesBigInt')
  assert.equal(raw.status, 500)
  assert.equal(raw.text, '')
})

void test('a code step runs on its mapped input', async () => {
  assert.deepEqual((await execute('doubles', { total: 4 })).json, { output: { doubled: 8 } })
})

void test('a code step that throws is stated like a read', async () => {
  const failure = stated(await execute('doubles', { total: -1 }))
  assert.equal(failure.retryable, true)
  assert.match(failure.message, /no negative totals/)
})

void test('a code step with no body says so', async () => {
  const failure = stated(await execute('noBody'))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /NoBody has no run method/)
})

void test('a notification answers its message as a preview', async () => {
  assert.deepEqual((await execute('told')).json, { preview: 'Order A-1 is done' })
})

void test('a step the worker does not run says so', async () => {
  const failure = stated(await execute('sorted'))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /sorted is not a step the worker runs/)
})
