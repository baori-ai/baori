import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import { Agent, AI, resetFakes, Tool } from '../src/testing/index.js'
import type { RunningWorker } from '../src/worker/index.js'
import Inner from './__fixtures__/worker-shop/app/agents/inner/Inner.js'
import Shop from './__fixtures__/worker-shop/app/agents/shop/Shop.js'
import { FakedTool } from './__fixtures__/worker-shop/app/tools/basic.js'
import { InnerStep, NoFakeStep } from './__fixtures__/worker-shop/app/tools/steps.js'
import { context, post, startShop, stated } from './worker-support.js'

const running: RunningWorker[] = []

async function shop(): Promise<RunningWorker> {
  const worker = await startShop()
  running.push(worker)
  return worker
}

afterEach(async () => {
  await Promise.all(running.splice(0).map((worker) => worker.stop()))
  resetFakes()
})

const fake = (worker: RunningWorker, path: string) =>
  post(worker, '/fake', { path, step: path, input: { subject: 'Refund' } })

void test('an AI step answers from the fake in app/fakes at zero tokens', async () => {
  const { json } = await fake(await shop(), 'sorted')
  assert.deepEqual(json, {
    output: { kind: 'from Refund' },
    cost: { tokensIn: 0, tokensOut: 0 },
  })
})

void test('an AI step with no fake is a stated failure naming the class', async () => {
  const failure = stated(await fake(await shop(), 'noFake'))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /no AI.fake for NoFakeStep/)
  assert.doesNotMatch(failure.message, /Agent.fake/)
})

void test('a fake from the test process overrides app/fakes', async () => {
  AI.fake(NoFakeStep, { kind: 'from the test' })
  assert.deepEqual((await fake(await shop(), 'noFake')).json.output, { kind: 'from the test' })
})

void test('an AI fake that breaks its output is a stated failure', async () => {
  AI.fake(NoFakeStep, { kind: 7 } as never)
  const failure = stated(await fake(await shop(), 'noFake'))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /AI.fake of NoFakeStep breaks its output/)
})

void test('asking for a fake of a step that is no AI step says so', async () => {
  assert.match(stated(await fake(await shop(), 'doubles')).message, /doubles is not an AI step/)
})

void test('AC-20: Agent.fake on a sub-agent does not cover an inner AI step, and says so', async () => {
  Agent.fake(Inner, { kind: 'faked' })
  const failure = stated(await fake(await shop(), 'inner.kind'))
  assert.equal(failure.retryable, false)
  assert.match(failure.message, /no AI.fake for InnerStep/)
  assert.match(failure.message, /sits in the sub-agent Inner, and Agent.fake does not cover it/)
})

void test('an inner AI step answers from its own fake', async () => {
  AI.fake(InnerStep, { kind: 'inner' })
  assert.deepEqual((await fake(await shop(), 'inner.kind')).json.output, { kind: 'inner' })
})

void test('Tool.fake with a value replaces the body', async () => {
  Tool.fake(FakedTool, { total: 9 })
  const worker = await shop()
  const { json } = await post(worker, '/execute', { path: 'fakedTool', input: {}, context })
  assert.deepEqual(json, { output: { total: 9 } })
})

void test('Tool.fake with undefined means found nothing, and the real body does not run', async () => {
  Tool.fake(FakedTool, undefined)
  const worker = await shop()
  const raw = await post(worker, '/execute', { path: 'fakedTool', input: {}, context })
  assert.equal(raw.status, 200)
  assert.deepEqual(raw.json, {})
})

void test('with no fake, the real tool body runs and its throw is stated', async () => {
  const worker = await shop()
  const raw = await post(worker, '/execute', { path: 'fakedTool', input: {}, context })
  assert.match(stated(raw).message, /the real body of FakedTool ran/)
})

void test('the top agent gives its .output mapping', async () => {
  const worker = await shop()
  const { json } = await post(worker, '/output', { path: '', context })
  assert.deepEqual(json, { output: { subject: 'Refund', total: 140 } })
})

void test('a sub-agent with no mapping fills its output by name', async () => {
  const worker = await shop()
  const inner = { input: { subject: 'x' }, kind: 'sorted' }
  const { json } = await post(worker, '/output', { path: 'inner', context: inner })
  assert.deepEqual(json, { output: { kind: 'sorted' } })
})

void test('Agent.fake replaces the output of the top agent', async () => {
  Agent.fake(Shop, { subject: 'faked', total: 1 })
  const worker = await shop()
  const { json } = await post(worker, '/output', { path: '', context })
  assert.deepEqual(json, { output: { subject: 'faked', total: 1 } })
})

void test('Agent.fake replaces the output of a sub-agent', async () => {
  Agent.fake(Inner, { kind: 'faked' })
  const worker = await shop()
  const { json } = await post(worker, '/output', { path: 'inner', context })
  assert.deepEqual(json, { output: { kind: 'faked' } })
})

void test('an output for no such agent is a stated failure', async () => {
  const raw = await post(await shop(), '/output', { path: 'sorted', context })
  assert.match(stated(raw).message, /no agent at sorted/)
})

const reconcile = (worker: RunningWorker, path: string, operationId: string) =>
  post(worker, '/reconcile', { path, operationId })

void test('reconcile with a valid value is done with the output', async () => {
  const { json } = await reconcile(await shop(), 'payOnce', 'known')
  assert.deepEqual(json, {
    outcome: 'done',
    output: { effects: 1, operationId: 'known', attempt: 1 },
  })
})

void test('reconcile with nothing, no method or an invalid value stays unknown', async () => {
  const worker = await shop()
  for (const [path, id] of [
    ['payOnce', 'nobody'],
    ['payOnce', 'bad'],
    ['throwsWrite', 'any'],
  ] as const) {
    assert.deepEqual((await reconcile(worker, path, id)).json, { outcome: 'unknown' })
  }
})

void test('a reconcile that throws is a stated failure another try may help', async () => {
  const failure = stated(await reconcile(await shop(), 'payOnce', 'throws'))
  assert.equal(failure.retryable, true)
  assert.match(failure.message, /the provider is down/)
})

void test('reconcile on a step that is no tool says so', async () => {
  assert.match(stated(await reconcile(await shop(), 'doubles', 'x')).message, /is not a tool/)
})
