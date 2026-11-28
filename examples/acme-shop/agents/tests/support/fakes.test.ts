import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { BuildError, compileAgent } from 'baori'
import { AI, resetFakes } from 'baori/testing'
import { startWorker, type RunningWorker } from 'baori/worker'

import { ClassifyTicket } from '../../app/support/steps/ClassifyTicket.js'

const root = fileURLToPath(new URL('../..', import.meta.url))
const running: RunningWorker[] = []

async function startShop(): Promise<RunningWorker> {
  const plan = await compileAgent({ root, agent: 'refund' })
  const worker = await startWorker({ root, plan, port: 0 })
  running.push(worker)
  return worker
}

async function classify(worker: RunningWorker): Promise<unknown> {
  const answer = await fetch(`${worker.url}/fake`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({
      agent: 'refund',
      path: 'type',
      step: 'classify-ticket',
      input: { subject: 'Refund', body: 'Torn.' },
    }),
  })
  return answer.json()
}

afterEach(async () => {
  await Promise.all(running.splice(0).map((worker) => worker.stop()))
  resetFakes()
})

void test('AC-21: the fake in app/fakes answers the AI step at zero tokens', async () => {
  assert.deepEqual(await classify(await startShop()), {
    output: { type: 'refund' },
    cost: { tokensIn: 0, tokensOut: 0 },
  })
})

void test('AC-21: a fake from the test process overrides app/fakes through startWorker', async () => {
  AI.fake(ClassifyTicket, { type: 'question' })
  const answer = (await classify(await startShop())) as { output: unknown }
  assert.deepEqual(answer.output, { type: 'question' })
})

void test('AC-21: resetFakes after stop clears the override', async () => {
  AI.fake(ClassifyTicket, { type: 'question' })
  const worker = await startShop()
  await worker.stop()
  running.length = 0
  resetFakes()
  const answer = (await classify(await startShop())) as { output: unknown }
  assert.deepEqual(answer.output, { type: 'refund' })
})

void test('AC-21: a function answer from the test process stops the start', async () => {
  AI.fake(ClassifyTicket, () => ({ type: 'question' as const }))
  await assert.rejects(startShop(), (error) => {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, 'fake-function-from-test')
    return true
  })
})
