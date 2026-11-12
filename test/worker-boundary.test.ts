import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { startGuard } from './worker-guard.js'
import {
  finished,
  framework,
  startCanary,
  startRig,
  type Rig,
  type StreamEvent,
} from './worker-harness.js'
import { startTap } from './worker-tap.js'

const root = fileURLToPath(new URL('./__fixtures__/sealed-shop/', import.meta.url))
const outside = mkdtempSync(join(tmpdir(), 'baori-outside-'))
let canary: Awaited<ReturnType<typeof startCanary>>

before(async () => {
  canary = await startCanary()
})

after(() => {
  canary.stop()
  rmSync(outside, { recursive: true, force: true })
})

async function played(agent: string, input: unknown): Promise<{ rig: Rig; events: StreamEvent[] }> {
  const rig = await startRig({ root, agent })
  const runId = await rig.guard.start(agent, input)
  return { rig, events: await rig.guard.events(runId, finished) }
}

const finishedSteps = (events: readonly StreamEvent[]): Map<unknown, unknown> =>
  new Map(
    events
      .filter((event) => event.type === 'STEP_FINISHED')
      .map((event) => [event.stepName, event.status]),
  )

const attempts = (events: readonly StreamEvent[], path: string): number =>
  events.filter(
    (event) => event.type === 'TOOL_CALL_START' && String(event.toolCallId).startsWith(`${path}#`),
  ).length

const writeSends = (events: readonly StreamEvent[]): unknown[] =>
  events
    .filter((event) => event.name === 'write.sent')
    .map((event) => (event.value as { step: { path: unknown } }).step.path)

function expectDeniedFailure(events: readonly StreamEvent[]): void {
  const last = events.at(-1)
  assert.equal(last?.type, 'RUN_FINISHED')
  assert.equal(last.outcome, 'failed')
  const failed = events.find((event) => event.type === 'STEP_FINISHED' && event.status === 'failed')
  assert.match(String(failed?.error), /ERR_ACCESS_DENIED/)
}

void test('AC-9: with coverage off, the child holds only TMPDIR and no flag that widens it', async () => {
  const parent = { BAORI_FAKE_KEY: 'fake-key', NODE_OPTIONS: '--no-warnings' }
  Object.assign(process.env, parent)
  const rig = await startRig({ root, agent: 'reports' })
  for (const name of Object.keys(parent)) Reflect.deleteProperty(process.env, name)
  const runId = await rig.guard.start('reports', {})
  const events = await rig.guard.events(runId, finished)
  await rig.stop()
  const { env, flags } = events.at(-1)?.result as { env: Record<string, string>; flags: string[] }
  assert.deepEqual(Object.keys(env), ['TMPDIR'])
  for (const flag of [
    '--allow-net',
    '--allow-child-process',
    '--allow-worker',
    '--allow-inspector',
  ]) {
    assert.ok(!flags.some((one) => one.startsWith(flag)), flag)
  }
  assert.ok(flags.includes('--permission'))
})

void test('AC-24: a required read that tries the network fails the run after one attempt', async () => {
  const { rig, events } = await played('read-denied', { port: canary.port })
  await rig.stop()
  expectDeniedFailure(events)
  assert.equal(attempts(events, 'readsNetwork'), 1)
  assert.equal(finishedSteps(events).has('plain'), false)
  assert.equal(finishedSteps(events).has('pay'), false)
  assert.deepEqual(writeSends(events), [])
  assert.equal(canary.count(), 0)
})

void test('AC-24: a denied write has its one attempt, nothing leaves the process and no further write.sent', async () => {
  const { rig, events } = await played('write-denied', { port: canary.port })
  await rig.stop()
  expectDeniedFailure(events)
  assert.deepEqual(writeSends(events), ['writesNetwork'])
  assert.equal(attempts(events, 'writesNetwork'), 1)
  assert.equal(canary.count(), 0)
  assert.equal(finishedSteps(events).get('writesNetwork'), 'failed')
  const further = events.filter((event) => ['plain', 'pay'].includes(String(event.stepName)))
  assert.deepEqual(further, [])
  assert.equal(attempts(events, 'pay'), 0)
})

void test('AC-25: a write outside scratch fails the run and leaves nothing, and one inside stands', async () => {
  const target = join(outside, 'written.txt')
  const { rig, events } = await played('outside', { target })
  await rig.stop()
  expectDeniedFailure(events)
  assert.equal(existsSync(target), false)
  assert.equal(finishedSteps(events).get('writesInside'), 'done')
})

void test('AC-26: a denial on an optional step gives undefined and the run goes on', async () => {
  const { rig, events } = await played('lenient', { port: canary.port })
  await rig.stop()
  assert.equal(events.at(-1)?.outcome, 'completed')
  assert.equal(finishedSteps(events).get('readsNetwork'), 'failed')
  assert.equal(finishedSteps(events).get('plain'), 'done')
  assert.equal(canary.count(), 0)
})

void test('AC-26: a tool catching its own denial returns normally, and the stream shows nothing', async () => {
  const { rig, events } = await played('lenient', { port: canary.port })
  await rig.stop()
  assert.equal(finishedSteps(events).get('catchesDenial'), 'done')
  const caught = events.filter((event) => event.stepName === 'catchesDenial')
  assert.doesNotMatch(JSON.stringify(caught), /ERR_ACCESS_DENIED/)
  assert.equal(canary.count(), 0)
})

void test('AC-26: a denial on a step with orUse runs the fallback', async () => {
  const { rig, events } = await played('fallback', { port: canary.port })
  await rig.stop()
  assert.equal(events.at(-1)?.outcome, 'completed')
  assert.ok(events.some((event) => event.name === 'fallback.used'))
  assert.equal(finishedSteps(events).get('readsNetwork.catchesDenial'), 'done')
  assert.equal(canary.count(), 0)
})

const memoryKey = 'canary-memory-key-7Qd2'
const tenant = 'default'
const customerId = 'cust-canary-5521'
const personal = 'Saskia Verhoeven-Canary'

async function tappedNotebook(): Promise<{ heard: readonly string[]; events: StreamEvent[] }> {
  const { compileAgent, startWorker } = await framework()
  const plan = await compileAgent({ root, agent: 'notebook' })
  const worker = await startWorker({ root, plan, port: 0 })
  const tap = await startTap(worker.url)
  const plans = mkdtempSync(join(tmpdir(), 'baori-plans-'))
  writeFileSync(join(plans, 'notebook.json'), JSON.stringify(plan))
  process.env.BAORI_MEMORY_KEY = memoryKey
  const guard = await startGuard(plans, tap.url, root).finally(() => {
    Reflect.deleteProperty(process.env, 'BAORI_MEMORY_KEY')
  })
  const question = 'When do you answer mail?'
  const first = await guard.start('notebook', { customerId, name: personal, question })
  const events = await guard.events(first, finished)
  const second = await guard.start('notebook', { customerId, question })
  events.push(...(await guard.events(second, finished)))
  await guard.stop()
  await worker.stop()
  tap.stop()
  return { heard: tap.heard(), events }
}

void test('AC-60: the sealed child never receives the memory key or the tenant on any message', async () => {
  const { heard, events } = await tappedNotebook()
  assert.deepEqual(
    events.filter((event) => event.type === 'RUN_FINISHED').map((event) => event.outcome),
    ['completed', 'completed'],
  )
  for (const message of heard) {
    assert.ok(!message.includes(memoryKey), `the key on ${message}`)
    assert.ok(!message.includes(`"${tenant}"`), `the tenant on ${message}`)
    assert.ok(!message.includes('"tenant"'), `a tenant field on ${message}`)
  }
  const seen = events.filter((event) => event.stepName === 'sees' && event.type === 'STEP_FINISHED')
  const { env, given } = seen.at(-1)?.output as { env: Record<string, string>; given: string }
  assert.deepEqual(Object.keys(env), ['TMPDIR'])
  assert.ok(given.includes('nine to five'), given)
  const recalled = new RegExp(`"notes":\\{[^}]*"name":"${personal}"`)
  assert.ok(
    heard.some((message) => recalled.test(message)),
    'the recalled note reached the child',
  )
  assert.ok(!given.includes(memoryKey) && !given.includes(`"${tenant}"`), given)
})

void test('AC-60: a recalled personal value and the customer id reach the child but no event in clear', async () => {
  const { events } = await tappedNotebook()
  const later = events.slice(events.findIndex((event) => event.type === 'RUN_FINISHED') + 1)
  const sees = later.find((event) => event.stepName === 'sees' && event.type === 'STEP_STARTED')
  assert.deepEqual((sees?.input as { notes: unknown }).notes, {
    name: 'hidden:personal',
    contacts: 1,
  })
  assert.doesNotMatch(JSON.stringify(later), new RegExp(personal))
  assert.doesNotMatch(JSON.stringify(events), new RegExp(customerId))
})
