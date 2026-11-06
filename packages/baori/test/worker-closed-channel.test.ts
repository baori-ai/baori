import assert from 'node:assert/strict'
import { EventEmitter } from 'node:events'
import type { ChildProcess } from 'node:child_process'
import { mkdtempSync, realpathSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { BuildError } from '../src/index.js'
import { shapeAnswer, answerLimit } from '../src/worker/answer-shape.js'
import { untilReady } from '../src/worker/child-start.js'
import type { Settled, StartMessage } from '../src/worker/messages.js'
import { startSealedChild } from '../src/worker/sealed-child.js'
import { context, post, shopPlan, shopRoot, startShop } from './worker-support.js'

const within = async <T>(work: Promise<T>, ms: number, what: string): Promise<T> => {
  const deadline = performance.now() + ms
  const state = { settled: false }
  const watched = work.finally(() => {
    state.settled = true
  })
  watched.catch(() => undefined)
  while (!state.settled && performance.now() < deadline) {
    await new Promise((resolve) => setImmediate(resolve))
  }
  if (!state.settled) throw new Error(`${what} took over ${String(ms)} ms`)
  return watched
}

void test('a call after the channel has closed gets no usable answer, within a bound', async () => {
  const scratch = realpathSync(mkdtempSync(join(tmpdir(), 'baori-closed-')))
  const child = await startSealedChild({
    scratch,
    start: { root: shopRoot, plans: [await shopPlan()], fakes: [] },
  })
  const stopping = child.stop()
  const body = { agent: 'shop', path: 'reports', input: {}, context }
  const one = await within(child.call('/execute', body), 5_000, 'the first call')
  const two = await within(child.call('/execute', body), 5_000, 'the second call')
  assert.deepEqual([one, two], [{ kind: 'none' }, { kind: 'none' }])
  await within(stopping, 30_000, 'the stop')
  rmSync(scratch, { recursive: true, force: true })
})

void test('a tool calling process.disconnect leaves later calls answering', async () => {
  const worker = await startShop()
  const tried = await post(worker, '/execute', { path: 'disconnects', input: {}, context })
  assert.deepEqual(tried.json, { output: { tried: true } })
  const next = await within(
    post(worker, '/execute', { path: 'reports', input: {}, context }),
    5_000,
    'the next call',
  )
  assert.equal(next.status, 200)
  assert.equal(typeof (next.json.output as { pid: number }).pid, 'number')
  await within(worker.stop(), 30_000, 'the stop')
})

const start = {} as StartMessage

function fakeChild(replies: Readonly<Record<string, unknown>> = {}): ChildProcess {
  const fake = new EventEmitter()
  const send = (message: unknown, done: (error: Error | null) => void): boolean => {
    if (message === start && replies.sendFails !== undefined) done(new Error('channel closed'))
    else done(null)
    if (message === start && replies.heard === true) fake.emit('message', { heard: true })
    return true
  }
  return Object.assign(fake, { send }) as unknown as ChildProcess
}

void test('a child that never hears its start stops the start at the deadline, and says so', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const child = fakeChild()
  const waiting = untilReady(child, start, 20)
  child.emit('message', { hello: true })
  t.mock.timers.tick(20)
  await assert.rejects(waiting, (error: unknown) => {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, 'worker-start-failed')
    assert.match(error.message, /did not hear its start in time/)
    return true
  })
  assert.equal(child.listenerCount('message'), 0)
})

void test('a child that heard its start may load past the deadline', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const child = fakeChild({ heard: true })
  const waiting = untilReady(child, start, 20)
  child.emit('message', { hello: true })
  t.mock.timers.tick(60)
  child.emit('message', { ready: true })
  await waiting
})

void test('a closed channel at the start stops the start with its reason', async () => {
  const child = fakeChild({ sendFails: true })
  const waiting = untilReady(child, start, 5_000)
  child.emit('message', { hello: true })
  await assert.rejects(waiting, /channel closed/)
})

const failureOf = (message: string): { message: string; retryable: boolean } => {
  const settled: Settled = { kind: 'stated', failure: { message, retryable: true } }
  const shaped = shapeAnswer(settled, { route: '/execute', path: 'p', isWrite: false })
  assert.equal(shaped.status, 200)
  const body = shaped.body ?? ''
  assert.ok(Buffer.byteLength(body) <= answerLimit, String(Buffer.byteLength(body)))
  return (JSON.parse(body) as { error: { message: string; retryable: boolean } }).error
}

void test('a stated failure stays whole under the 16 MiB', () => {
  assert.deepEqual(failureOf('it broke'), { message: 'it broke', retryable: true })
})

for (const [name, unit] of [
  ['plain text', 'x'],
  ['what JSON escapes to six bytes', '\u0001'],
] as const) {
  void test(`a stated failure of ${name} over the 16 MiB is cut to fit, and stays stated`, () => {
    const failure = failureOf(unit.repeat(answerLimit + 1))
    assert.equal(failure.retryable, true)
    assert.match(failure.message, /message cut to the 16 MiB the guard reads/)
  })
}
