import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import { BuildError } from '../src/index.js'
import { AI, Agent, resetFakes, Tool } from '../src/testing/index.js'
import {
  answerOf,
  applyFakes,
  fakeOf,
  fakeSnapshot,
  workerStarted,
  workerStopped,
} from '../src/testing/registry.js'
import { startWorker } from '../src/worker/index.js'
import { FindOrder } from './__fixtures__/worker-shop/app/tools/basic.js'
import { NoFakeStep, SortTicket } from './__fixtures__/worker-shop/app/tools/steps.js'
import { shopPlan, shopRoot, startShop } from './worker-support.js'

afterEach(() => {
  resetFakes()
})

const codeOf = (work: () => unknown): string => {
  try {
    work()
  } catch (error) {
    assert.ok(error instanceof BuildError)
    return error.code
  }
  return assert.fail('it did not throw')
}

void test('a fake is kept by the name of its class and its kind', () => {
  AI.fake(SortTicket, { kind: 'a' })
  assert.deepEqual(fakeOf('ai', 'SortTicket')?.answer, { kind: 'a' })
  assert.equal(fakeOf('tool', 'SortTicket'), undefined)
})

void test('a later registration wins', () => {
  AI.fake(SortTicket, { kind: 'first' })
  AI.fake(SortTicket, { kind: 'second' })
  assert.deepEqual(fakeOf('ai', 'SortTicket')?.answer, { kind: 'second' })
})

void test('a fake answer may be a function of the input', () => {
  AI.fake(SortTicket, ({ subject }) => ({ kind: subject }))
  const fake = fakeOf('ai', 'SortTicket')
  assert.ok(fake)
  assert.deepEqual(answerOf(fake, { subject: 'x' }), { kind: 'x' })
})

void test('resetFakes clears every fake', () => {
  Tool.fake(FindOrder, { total: 1 })
  resetFakes()
  assert.equal(fakeOf('tool', 'FindOrder'), undefined)
})

void test('a nameless class is refused with a code', () => {
  const nameless = (() => class extends NoFakeStep {})()
  Reflect.defineProperty(nameless, 'name', { value: '' })
  assert.equal(
    codeOf(() => {
      Agent.fake(nameless, { kind: 'x' })
    }),
    'fake-nameless-class',
  )
})

void test('an explicit undefined survives the snapshot as found nothing', () => {
  Tool.fake(FindOrder, undefined)
  const snapshot = fakeSnapshot()
  assert.deepEqual(snapshot, [{ kind: 'tool', name: 'FindOrder' }])
  resetFakes()
  applyFakes(JSON.parse(JSON.stringify(snapshot)) as typeof snapshot)
  const fake = fakeOf('tool', 'FindOrder')
  assert.ok(fake)
  assert.equal(fake.answer, undefined)
})

void test('a function answer stops the worker starting, saying to register it in app/fakes', async () => {
  AI.fake(SortTicket, () => ({ kind: 'x' }))
  await assert.rejects(
    startWorker({ root: shopRoot, plan: await shopPlan(), port: 0 }),
    (error) => {
      assert.ok(error instanceof BuildError)
      assert.equal(error.code, 'fake-function-from-test')
      assert.match(error.message, /app\/fakes/)
      return true
    },
  )
})

void test('a registration or a reset while a worker runs throws, and works after stop', async () => {
  const worker = await startShop()
  assert.equal(
    codeOf(() => {
      AI.fake(SortTicket, { kind: 'x' })
    }),
    'fake-after-worker-start',
  )
  assert.equal(codeOf(resetFakes), 'fake-after-worker-start')
  await worker.stop()
  AI.fake(SortTicket, { kind: 'x' })
  assert.deepEqual(fakeOf('ai', 'SortTicket')?.answer, { kind: 'x' })
})

void test('the mark of a running worker goes with its stop', () => {
  workerStarted()
  workerStopped()
  resetFakes()
  assert.equal(fakeOf('ai', 'SortTicket'), undefined)
})
