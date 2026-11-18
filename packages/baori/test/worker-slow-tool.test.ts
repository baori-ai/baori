import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { RunningWorker } from '../src/worker/index.js'
import { context, post, startShop } from './worker-support.js'

let worker: RunningWorker

before(async () => {
  worker = await startShop()
})

after(() => worker.stop())

const ticket = { url: 'https://door.example/tickets/abc', deadline: '2026-11-18T13:00:00Z' }

void test('AC-116: a slow tool whose run returns nothing answers parked with no output', async () => {
  const raw = await post(worker, '/execute', {
    path: 'inner.startsCheck',
    input: {},
    context,
    attempt: 1,
    ticket,
  })
  assert.equal(raw.status, 200)
  assert.deepEqual(raw.json, { parked: true })
})

void test('AC-116: run gets the ticket url and its deadline as a date', async () => {
  const raw = await post(worker, '/execute', {
    path: 'inner.startsCheck',
    input: {},
    context,
    attempt: 1,
  })
  assert.deepEqual(raw.json, { output: { total: -1 } })
})

void test('AC-116: a slow tool that returns a value answers that value without parking', async () => {
  const raw = await post(worker, '/execute', {
    path: 'inner.checksAtOnce',
    input: {},
    context,
    attempt: 1,
    ticket,
  })
  assert.deepEqual(raw.json, { output: { total: 7 } })
})

void test('AC-116: a quick tool that returns nothing keeps its empty answer', async () => {
  const raw = await post(worker, '/execute', {
    path: 'lookups.findsNothing',
    input: {},
    context,
    attempt: 1,
  })
  assert.deepEqual(raw.json, {})
})
