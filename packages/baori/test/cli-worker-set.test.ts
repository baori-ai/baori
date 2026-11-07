import assert from 'node:assert/strict'
import { createServer } from 'node:http'
import { test } from 'node:test'

import { retireDone, workerSetOf } from '../src/cli/dev/worker-set.js'
import type { ChildExit, RunningWorker } from '../src/worker/index.js'

interface FakeWorker extends RunningWorker {
  readonly end: (exit: ChildExit) => void
  readonly stops: () => number
}

function fakeWorker(url: string): FakeWorker {
  let end: (exit: ChildExit) => void = () => undefined
  let stops = 0
  const exited = new Promise<ChildExit>((resolve) => {
    end = resolve
  })
  return {
    url,
    exited,
    end,
    stop: () => {
      stops += 1
      return Promise.resolve()
    },
    stops: () => stops,
  }
}

const row = (generation: number, current: boolean, liveRuns: number) => ({
  generation,
  address: `http://${String(generation)}`,
  current,
  liveRuns,
})

void test('AC-18: an old worker stops once it has no live run, and not before', async () => {
  const old = fakeWorker('http://old')
  const set = workerSetOf(old)
  const next = fakeWorker('http://new')
  set.add(next, 1)
  await set.retire([row(0, false, 1), row(1, true, 0)])
  assert.equal(old.stops(), 0)
  await set.retire([row(0, false, 0), row(1, true, 0)])
  assert.equal(old.stops(), 1)
  assert.equal(next.stops(), 0)
  assert.equal(set.count(), 1)
})

void test('AC-18: a current worker with no run stays, and a row dev no longer runs is passed over', async () => {
  const only = fakeWorker('http://only')
  const set = workerSetOf(only)
  await set.retire([row(0, true, 0), row(7, false, 0)])
  assert.equal(only.stops(), 0)
})

void test('AC-20: a worker dying uninvited ends the set with its exit', async () => {
  const worker = fakeWorker('http://w')
  const set = workerSetOf(worker)
  worker.end({ code: 3, signal: null })
  assert.deepEqual(await set.part.exited, { code: 3, signal: null })
})

void test('AC-18: a worker stopped because it retired does not end dev', async () => {
  const old = fakeWorker('http://old')
  const set = workerSetOf(old)
  const next = fakeWorker('http://new')
  set.add(next, 1)
  await set.retire([row(0, false, 0)])
  old.end({ code: 0, signal: null })
  next.end({ code: 9, signal: null })
  assert.deepEqual(await set.part.exited, { code: 9, signal: null })
})

void test('AC-18: a stop stops every worker still running', async () => {
  const old = fakeWorker('http://old')
  const next = fakeWorker('http://new')
  const set = workerSetOf(old)
  set.add(next, 1)
  await set.part.stop()
  assert.equal(old.stops(), 1)
  assert.equal(next.stops(), 1)
  assert.equal(set.count(), 0)
})

void test('FR-19: a retired row on an address that came back never stops the worker now on it', async () => {
  const old = fakeWorker('http://reused')
  const set = workerSetOf(old)
  const current = fakeWorker('http://reused')
  set.add(current, 1)
  await set.retire([row(0, false, 0), { ...row(1, true, 0), address: 'http://reused' }])
  assert.equal(old.stops(), 1)
  assert.equal(current.stops(), 0)
  assert.equal(set.count(), 1)
  await set.retire([row(0, false, 0), row(1, true, 0)])
  assert.equal(current.stops(), 0)
})

void test('FR-19: an old worker exiting after its address came back does not end dev', async () => {
  const old = fakeWorker('http://reused')
  const set = workerSetOf(old)
  const current = fakeWorker('http://reused')
  set.add(current, 1)
  await set.retire([row(0, false, 0)])
  old.end({ code: 0, signal: null })
  await Promise.resolve()
  current.end({ code: 4, signal: null })
  assert.deepEqual(await set.part.exited, { code: 4, signal: null })
})

const listening = (answer: string, status = 200): Promise<{ url: string; close: () => void }> =>
  new Promise((resolve) => {
    const server = createServer((_, response) => {
      response.writeHead(status, { 'content-type': 'application/json' })
      response.end(answer)
    })
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address() as { port: number }
      resolve({
        url: `http://127.0.0.1:${String(port)}`,
        close: () => {
          server.close()
        },
      })
    })
  })

void test('AC-18: reading the list stops a done worker, and a guard with no answer changes nothing', async () => {
  const old = fakeWorker('http://old')
  const set = workerSetOf(old)
  const guard = await listening(JSON.stringify({ workers: [row(0, false, 0)] }))
  await retireDone(guard.url, set)
  guard.close()
  assert.equal(old.stops(), 1)
  const other = fakeWorker('http://other')
  const second = workerSetOf(other)
  const broken = await listening('{}', 500)
  await retireDone(broken.url, second)
  broken.close()
  await retireDone('http://127.0.0.1:1', second)
  assert.equal(other.stops(), 0)
})
