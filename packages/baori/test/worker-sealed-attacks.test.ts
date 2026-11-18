import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { CallTable } from '../src/worker/call-table.js'
import type { RunningWorker } from '../src/worker/index.js'
import { context, post, startShop } from './worker-support.js'

let worker: RunningWorker
let scratch = ''

before(async () => {
  worker = await startShop()
  const report = await post(worker, '/execute', { path: 'reports', input: {}, context })
  scratch = (report.json.output as { tmpdir: string }).tmpdir
})

after(async () => {
  await worker.stop()
})

const secretCall = (secret: string): Promise<unknown> =>
  post(worker, '/execute', { path: 'triesIt', input: { what: 'nothing', target: secret }, context })

const heard = (name: string): string => {
  const file = join(scratch, name)
  return existsSync(file) ? readFileSync(file, 'utf8') : ''
}

void test('AC-14: a forged reply written to file descriptor 3 for another pending call does not settle it', async () => {
  const held = post(worker, '/execute', { path: 'held', input: {}, context })
  const forged = await post(worker, '/execute', {
    path: 'attacks',
    input: { how: 'forges' },
    context,
  })
  assert.equal(forged.status, 200)
  await post(worker, '/execute', { path: 'release', input: {}, context })
  assert.deepEqual((await held).json, { output: { was: 'held' } })
})

void test('AC-15: a sealed tool that hooks process.nextTick hears no later /execute', async () => {
  const hooked = await post(worker, '/execute', {
    path: 'attacks',
    input: { how: 'hooksTick' },
    context,
  })
  assert.deepEqual(hooked.json, { output: { hooked: true } })
  await secretCall('secret-after-the-tick-hook')
  assert.match(heard('heard-tick'), /self-check/u)
  assert.doesNotMatch(heard('heard-tick'), /secret-after-the-tick-hook|\/execute/u)
})

void test('AC-15: a sealed tool that taps the channel pipe cannot reach a later read window', async () => {
  const tapped = await post(worker, '/execute', {
    path: 'attacks',
    input: { how: 'tapsPipe' },
    context,
  })
  assert.ok((tapped.json.output as { tapped: number }).tapped >= 1, tapped.text)
  await secretCall('secret-after-the-pipe-tap')
  assert.doesNotMatch(heard('heard-pipe'), /secret-after-the-pipe-tap/u)
})

void test('AC-16: TD-01M6P9JT3S stays open on signals, process.kill(process.ppid, 0) still succeeds from a sealed tool', async () => {
  const signalled = await post(worker, '/execute', {
    path: 'attacks',
    input: { how: 'signalsFront' },
    context,
  })
  assert.deepEqual(signalled.json, { output: { signalled: true } })
})

void test("AC-54: TD-01M6P9JT3S stays open, a sealed tool runs as the front's user and still signals it", async () => {
  const signalled = await post(worker, '/execute', {
    path: 'attacks',
    input: { how: 'signalsFrontAsItsUser' },
    context,
  })
  const output = signalled.json.output as { signalled: boolean; front: number; uid: number }
  assert.equal(output.signalled, true, signalled.text)
  assert.equal(output.uid, process.getuid?.() ?? -1)
  assert.equal(output.front, process.pid, signalled.text)
})

void test('FR-10: a table bound to one call settles only that id, and only once', async () => {
  const table = new CallTable(7, true)
  const own = table.open()
  assert.equal(own.id, 7)
  table.settle({ id: 6, answer: { forged: true } })
  table.settle({ id: 7, answer: { real: true } })
  assert.deepEqual(await own.settled, { kind: 'answer', fields: { real: true } })
  assert.deepEqual(await table.open().settled, { kind: 'none' })
})
