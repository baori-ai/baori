import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compileAgent } from '../src/index.js'
import { startWorker, type RunningWorker } from '../src/worker/index.js'
import { rootOf } from './__fixtures__/compile.js'
import { shopPlan, shopRoot } from './worker-support.js'

const root = rootOf('cli-shop')
const planOf = (agent: string) => compileAgent({ root, agent })
const context = { input: { size: 10 } }

async function call(worker: RunningWorker, route: string, body: object) {
  const response = await fetch(worker.url + route, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(body),
  })
  const text = await response.text()
  return { status: response.status, text }
}

async function withBoth(
  body: (worker: RunningWorker, logs: string[]) => Promise<void>,
): Promise<void> {
  const logs: string[] = []
  const plans = [await planOf('alpha'), await planOf('beta')]
  const worker = await startWorker({
    root,
    plans,
    port: 0,
    onLog: (line) => logs.push(line),
  })
  try {
    await body(worker, logs)
  } finally {
    await worker.stop()
  }
}

const choice = 'startWorker takes plan or plans, not both and not neither.'

void test('AC-9: startWorker refuses both plan and plans', async () => {
  const plan = await shopPlan()
  await assert.rejects(startWorker({ root: shopRoot, plan, plans: [plan], port: 0 }), {
    message: choice,
  })
})

void test('AC-9: startWorker refuses neither plan nor plans, an empty list included', async () => {
  await assert.rejects(startWorker({ root: shopRoot, port: 0 }), { message: choice })
  await assert.rejects(startWorker({ root: shopRoot, plans: [], port: 0 }), { message: choice })
})

void test('AC-8: an unknown name, __proto__ included, is refused before any answer runs', () =>
  withBoth(async (worker, logs) => {
    for (const agent of ['nobody', '__proto__', 'constructor']) {
      const body = { agent, path: 'prints', input: { size: 1 }, context, attempt: 1 }
      const { text } = await call(worker, '/execute', body)
      assert.ok(
        text.includes(`This worker runs alpha, beta, and the request names ${agent}.`),
        text,
      )
    }
    assert.ok(!logs.some((line) => line.includes('sealed-pid=')))
  }))

void test('AC-8: a write path shared by two agents is judged by each plan', () =>
  withBoth(async (worker) => {
    const asked = { path: 'big', input: {}, context: {}, attempt: 1 }
    const read = await call(worker, '/execute', { agent: 'alpha', ...asked })
    assert.ok(read.text.includes('over the 16 MiB'), read.text.slice(0, 200))
    const write = await call(worker, '/execute', { agent: 'beta', ...asked, operationId: 'op_1' })
    assert.equal(write.status, 500)
    assert.equal(write.text, '')
  }))

void test('AC-27: onLog takes each line the sealed process prints, split lines whole', () =>
  withBoth(async (worker, logs) => {
    const body = { agent: 'alpha', path: 'prints', input: { size: 3 }, context, attempt: 1 }
    await call(worker, '/execute', body)
    await worker.stop()
    assert.ok(logs.some((line) => /^sealed-pid=\d+$/.test(line)))
    assert.ok(logs.includes('on-stderr-xxx'))
    assert.ok(logs.includes('split line yyy'))
    assert.ok(!logs.some((line) => line.startsWith('BAORI_COVERAGE')))
  }))

void test('AC-9: with no onLog, a project printing past the pipe size does not block', async () => {
  const worker = await startWorker({ root, plan: await planOf('alpha'), port: 0 })
  const size = 1024 * 1024
  const body = { agent: 'alpha', path: 'prints', input: { size }, context, attempt: 1 }
  const { text } = await call(worker, '/execute', body)
  assert.ok(text.includes('printed'), text.slice(0, 200))
  await worker.stop()
})

void test('exited says how the sealed process ended', async () => {
  const worker = await startWorker({ root, plan: await planOf('beta'), port: 0 })
  await worker.stop()
  assert.deepEqual(await worker.exited, { code: 0, signal: null })
})
