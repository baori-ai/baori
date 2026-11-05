import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { RunningWorker } from '../src/worker/index.js'
import { context, post, startShop, stated } from './worker-support.js'

let worker: RunningWorker

before(async () => {
  worker = await startShop()
})

after(() => worker.stop())

const condition = (path: string, over: object = {}) =>
  post(worker, '/condition', { path, context, ...over })

void test('a condition that holds answers true and nothing else', async () => {
  const { json } = await condition('ask')
  assert.deepEqual(json, { result: true })
})

void test('a condition that does not hold answers false', async () => {
  const low = { input: { ...context.input, total: 40 } }
  assert.deepEqual((await condition('ask', { context: low })).json, { result: false })
})

void test('a gate answers its condition too', async () => {
  const gate = (await post(worker, '/condition', { path: 'unlessInputTotal', context })).json
  assert.deepEqual(gate, { result: true })
})

void test('a condition that gives an object is a stated failure naming the type', async () => {
  const failure = stated(await condition('bare'))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /must give true or false, and it gave an object/)
})

const notBooleans: readonly [string, string, RegExp][] = [
  ['undefined', 'givesNothing', /gave undefined/],
  ['a string', 'givesText', /gave string/],
  ['a promise', 'givesPromise', /gave a promise/],
]

for (const [name, path, words] of notBooleans) {
  void test(`a condition giving ${name} is a stated failure naming the type`, async () => {
    const failure = stated(await condition(path))
    assert.equal(failure.retryable, false)
    assert.match(failure.message, words)
  })
}

void test('a step with no condition says so', async () => {
  const failure = stated(await condition('sorted'))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /sorted has no condition/)
})

void test('a condition that throws is a stated failure', async () => {
  const failure = stated(await condition('ask', { context: {} }))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /ask threw/)
})
