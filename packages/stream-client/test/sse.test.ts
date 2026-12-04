import assert from 'node:assert/strict'
import { test } from 'node:test'

import { StreamClient } from '../src/client.ts'
import { referenceOf, resolve } from '../src/refs.ts'
import { sseDriver, sseIdleLimitMs } from '../src/sse.ts'
import type { StreamEvent } from '../src/types.ts'
import { FakeTimers, seqs, settle } from './support.ts'

function frames(...events: string[]): Response {
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(new TextEncoder().encode(events.join('')))
      controller.close()
    },
  })
  return new Response(body, { headers: { 'content-type': 'text/event-stream' } })
}

const stored = (seq: number, type = 'STEP_FINISHED'): string =>
  `id: ${String(seq)}\ndata: ${JSON.stringify({ type, runId: 'r', seq })}\n\n`

void test('the SSE driver reads from the last seq, shows text and heartbeats, and resumes after a close', async () => {
  const asked: string[] = []
  const answers = [
    frames(
      stored(1),
      'data: {"type":"CUSTOM","name":"model.text"}\n\n',
      ': heartbeat\n\n',
      stored(2),
    ),
    frames(stored(2), stored(3, 'RUN_FINISHED')),
  ]
  const shown: StreamEvent[] = []
  const texts: unknown[] = []
  const timers = new FakeTimers()
  const driver = sseDriver({
    base: 'https://agents.example',
    runId: 'r',
    headers: { authorization: 'Bearer k' },
    fetch: (url) => {
      asked.push(url as string)
      return Promise.resolve(answers.shift() ?? new Response(null, { status: 500 }))
    },
  })
  assert.equal(driver.idleLimitMs, sseIdleLimitMs)
  const client = new StreamClient({
    driver,
    timers,
    onEvent: (e) => shown.push(e),
    onText: (t) => texts.push(t),
  })
  client.start()
  await settle()
  timers.advance(1000)
  await settle()
  assert.deepEqual(asked, [
    'https://agents.example/api/runs/r/events?from=1',
    'https://agents.example/api/runs/r/events?from=3',
  ])
  assert.deepEqual(seqs(shown), [1, 2, 3])
  assert.equal(texts.length, 1)
  assert.ok(client.done)
})

void test('a refused or failed read closes, and a closed connection never reports', async () => {
  let closed = 0
  const sink = {
    event: () => undefined,
    text: () => undefined,
    heartbeat: () => undefined,
    closed: () => (closed += 1),
  }
  sseDriver({
    base: 'b',
    runId: 'r',
    fetch: () => Promise.resolve(new Response(null, { status: 403 })),
  }).open(1, sink)
  sseDriver({ base: 'b', runId: 'r', fetch: () => Promise.reject(new Error('down')) }).open(1, sink)
  const quiet = sseDriver({
    base: 'b',
    runId: 'r',
    fetch: () => new Promise<Response>(() => undefined),
  })
  quiet.open(1, sink).close()
  await settle()
  assert.equal(closed, 2)
})

void test('a reference is fetched from its href, and a body with none is given back', async () => {
  const body = {
    ref: { href: '/api/runs/r/refs/abc', bytes: 9, sha256: 'abc', mediaType: 'application/json' },
  }
  assert.equal(referenceOf({ ref: 'x' }), undefined)
  assert.equal(referenceOf(null), undefined)
  assert.equal(
    await resolve({ a: 1 }, () => Promise.reject(new Error('never'))).then(() => 'same'),
    'same',
  )
  const whole = await resolve(body, (href) => Promise.resolve(Response.json({ href })))
  assert.deepEqual(whole, { href: '/api/runs/r/refs/abc' })
  await assert.rejects(
    resolve(body, () => Promise.resolve(new Response('', { status: 403 }))),
    /403/,
  )
})
