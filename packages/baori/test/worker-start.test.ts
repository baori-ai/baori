import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync } from 'node:fs'
import { createServer } from 'node:net'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { BuildError } from '../src/index.js'
import { startWorker } from '../src/worker/index.js'
import { stepsOf } from './__fixtures__/compile.js'
import { context, post, shopPlan, shopRoot, startShop } from './worker-support.js'

const refusedWith = (code: string) => (error: unknown) => {
  assert.ok(error instanceof BuildError)
  assert.equal(error.code, code, error.message)
  return true
}

void test('host 0.0.0.0 is refused with its code', async () => {
  const plan = await shopPlan()
  const start = startWorker({ root: shopRoot, plan, host: '0.0.0.0', port: 0 })
  await assert.rejects(start, refusedWith('worker-host-not-local'))
})

void test('a name that only starts like loopback is refused with its code', async () => {
  const plan = await shopPlan()
  const start = startWorker({ root: shopRoot, plan, host: '127.evil.example', port: 0 })
  await assert.rejects(start, refusedWith('worker-host-not-local'))
})

void test('a taken port is refused with its code and names the port', async () => {
  const holder = createServer()
  await new Promise<void>((resolve) => holder.listen(0, '127.0.0.1', resolve))
  const address = holder.address()
  const port = typeof address === 'object' && address !== null ? address.port : 0
  await assert.rejects(startWorker({ root: shopRoot, plan: await shopPlan(), port }), (error) => {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, 'worker-port-taken')
    assert.match(error.message, new RegExp(String(port)))
    return true
  })
  holder.close()
})

void test('port 0 gives a url with the real port', async () => {
  const worker = await startShop()
  assert.match(worker.url, /^http:\/\/127\.0\.0\.1:[1-9]\d*$/)
  assert.equal((await fetch(`${worker.url}/health`)).status, 200)
  await worker.stop()
})

void test('a plan that does not fit its flow stops the start, naming the step', async () => {
  const plan = await shopPlan()
  const dropped = { ...plan, steps: stepsOf(plan.steps.filter((step) => step.id !== 'told')) }
  await assert.rejects(startWorker({ root: shopRoot, plan: dropped, port: 0 }), (error) => {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, 'worker-plan-mismatch')
    assert.match(error.message, /told/)
    return true
  })
})

void test('a plan whose step has another id stops the start, naming it', async () => {
  const plan = await shopPlan()
  const renamed = {
    ...plan,
    steps: stepsOf(
      plan.steps.map((step) => (step.id === 'told' ? { ...step, id: 'other' } : step)),
    ),
  }
  await assert.rejects(startWorker({ root: shopRoot, plan: renamed, port: 0 }), (error) => {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, 'worker-plan-mismatch')
    assert.match(error.message, /other/)
    return true
  })
})

void test('a plan whose step is another kind or lost its fallback stops the start', async () => {
  const plan = await shopPlan()
  const changed = plan.steps.map((step) => {
    if (step.id !== 'doubles') return step
    return { ...step, kind: 'wait' }
  })
  const start = startWorker({ root: shopRoot, plan: { ...plan, steps: changed } as never, port: 0 })
  await assert.rejects(start, refusedWith('worker-plan-mismatch'))
  const lost = plan.steps.map((step) => {
    if (step.id !== 'throwsRead') return step
    return Object.fromEntries(Object.entries(step).filter(([key]) => key !== 'orUse'))
  })
  const again = startWorker({ root: shopRoot, plan: { ...plan, steps: lost } as never, port: 0 })
  await assert.rejects(again, refusedWith('worker-plan-mismatch'))
})

void test('a plan for an agent the project does not have stops the start', async () => {
  const plan = { ...(await shopPlan()), agent: 'nobody' }
  await assert.rejects(
    startWorker({ root: shopRoot, plan, port: 0 }),
    refusedWith('missing-manifest'),
  )
})

void test('a project with no app folder stops the start with its code', async () => {
  const root = fileURLToPath(new URL('./__fixtures__/app-file/', import.meta.url))
  const start = startWorker({ root, plan: await shopPlan(), port: 0 })
  await assert.rejects(start, refusedWith('no-app-folder'))
})

void test('a project whose class exports no agent stops the start with the sentence', async () => {
  const root = fileURLToPath(new URL('./__fixtures__/worker-broken/', import.meta.url))
  const plan = { ...(await shopPlan()), agent: 'plain' }
  await assert.rejects(startWorker({ root, plan, port: 0 }), refusedWith('not-an-agent'))
})

void test('FR-10: a tool that exits fails only its own call, and the next call runs in a fresh child', async () => {
  const worker = await startShop()
  const gone = await post(worker, '/execute', { path: 'exits', input: {}, context })
  assert.equal(gone.status, 500)
  assert.equal(gone.text, '')
  assert.equal((await fetch(`${worker.url}/health`)).status, 200)
  const later = await post(worker, '/map', { path: 'sorted', context })
  assert.equal(later.status, 200)
  assert.deepEqual(later.json.input, { subject: 'Refund' })
  await worker.stop()
})

void test('a stalled call leaves health at 200, and its caller going away releases it', async () => {
  const worker = await startShop()
  const leaving = new AbortController()
  const stalled = fetch(`${worker.url}/execute`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ agent: 'shop', path: 'held', input: {}, context }),
    signal: leaving.signal,
  })
  assert.equal((await fetch(`${worker.url}/health`)).status, 200)
  leaving.abort()
  await assert.rejects(stalled, { name: 'AbortError' })
  const released = await post(worker, '/execute', { path: 'release', input: {}, context })
  assert.deepEqual(released.json, { output: { was: 'released' } })
  assert.equal((await fetch(`${worker.url}/health`)).status, 200)
  await worker.stop()
})

void test('two calls answered out of order each reach their own caller', async () => {
  const worker = await startShop()
  const held = post(worker, '/execute', { path: 'held', input: {}, context })
  const seen = await post(worker, '/map', { path: 'sorted', context })
  assert.deepEqual(seen.json.input, { subject: 'Refund' })
  const released = await post(worker, '/execute', { path: 'release', input: {}, context })
  assert.deepEqual(released.json, { output: { was: 'released' } })
  assert.deepEqual((await held).json, { output: { was: 'held' } })
  await worker.stop()
})

void test('stop with a timer left open ends the child in the bound and removes scratch', async () => {
  const worker = await startShop()
  const report = await post(worker, '/execute', { path: 'reports', input: {}, context })
  const { tmpdir: scratch } = report.json.output as { tmpdir: string }
  assert.equal(existsSync(scratch), true)
  await post(worker, '/execute', { path: 'leavesTimer', input: {}, context })
  await worker.stop()
  assert.equal(existsSync(scratch), false)
  await worker.stop()
})

async function untilThere(file: string): Promise<void> {
  const deadline = performance.now() + 10_000
  while (!existsSync(file) && performance.now() < deadline) {
    await new Promise((resolve) => setImmediate(resolve))
  }
}

void test('stop kills a child stuck in a loop within the bound', async () => {
  const worker = await startShop()
  const report = await post(worker, '/execute', { path: 'reports', input: {}, context })
  const { tmpdir: scratch } = report.json.output as { tmpdir: string }
  const stuck = post(worker, '/execute', { path: 'spins', input: {}, context }).catch(
    () => undefined,
  )
  await untilThere(join(scratch, 'spinning'))
  const started = performance.now()
  await worker.stop()
  const took = performance.now() - started
  assert.ok(took > 4_000 && took < 30_000, `it took ${String(took)} ms`)
  await stuck
})

const noStop = fileURLToPath(new URL('./__fixtures__/worker-no-stop.ts', import.meta.url))
const noStopLoop = fileURLToPath(new URL('./__fixtures__/worker-no-stop-loop.ts', import.meta.url))

function isGone(pid: number): boolean {
  try {
    process.kill(pid, 0)
    return false
  } catch {
    return true
  }
}

async function untilGone(pid: number): Promise<boolean> {
  const deadline = performance.now() + 10_000
  while (!isGone(pid) && performance.now() < deadline) {
    await new Promise((resolve) => setImmediate(resolve))
  }
  return isGone(pid)
}

const leavesNoChild = async (file: string): Promise<void> => {
  const script = spawnSync(process.execPath, ['--import', 'tsx', file], {
    encoding: 'utf8',
    timeout: 30_000,
  })
  assert.equal(script.status, 0, script.stderr)
  const pid = Number(script.stdout.trim())
  assert.ok(pid > 0, script.stdout)
  assert.equal(await untilGone(pid), true)
}

void test('a script that never calls stop ends, and leaves no child behind', async () => {
  await leavesNoChild(noStop)
})

void test('a script that never calls stop with a tool in a loop ends, and leaves no child behind', async () => {
  await leavesNoChild(noStopLoop)
})

void test('the port is free again after stop', async () => {
  const worker = await startShop()
  await worker.stop()
  await assert.rejects(fetch(`${worker.url}/health`))
})
