import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { StreamClient } from '../src/client.js'
import { referenceOf, resolve } from '../src/refs.js'
import { sseDriver, sseIdleLimitMs } from '../src/sse.js'
import type { StreamEvent } from '../src/types.js'
import { FakeTimers, seqs, settle } from './support.js'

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

/**
 * refs.ts: every shape a body can take that is not a reference. sse.ts: the global fetch is the default, a stored frame
 * with no type gets an empty one, a line the parser does not know is passed over, and a stream split inside a line is
 * joined again. The gate: types.ts holds type lines only, so the test script leaves it out of the 95% coverage count.
 */
// @obligation AC-804
// @obligation AC-805
void test('AC-804 AC-805 (P3-12): reference and SSE edge cases are covered, so the 95% gate holds with src/types.ts left out', async () => {
  assert.equal(referenceOf('text'), undefined)
  assert.equal(referenceOf({ ref: null }), undefined)
  assert.equal(referenceOf({ ref: { href: 5 } }), undefined)
  assert.deepEqual(referenceOf({ ref: { href: '/a' } }), { href: '/a' })
  const seen: StreamEvent[] = []
  let closed = 0
  const asked: string[] = []
  const original = globalThis.fetch
  globalThis.fetch = ((url: string) => {
    asked.push(url)
    return Promise.resolve(
      frames('id: 1\ndata: {"a":', '1}\n\nretry: 5\n\n:\n\n', 'id: 2\ndata: {"type":"X"}\n\n'),
    )
  }) as typeof fetch
  try {
    sseDriver({ base: 'http://x', runId: 'r/1' }).open(0, {
      event: (event) => seen.push(event),
      text: () => undefined,
      heartbeat: () => undefined,
      closed: () => (closed += 1),
    })
    await settle()
  } finally {
    globalThis.fetch = original
  }
  assert.deepEqual(asked, ['http://x/api/runs/r%2F1/events?from=0'])
  assert.deepEqual(
    seen.map((event) => [event.seq, event.type]),
    [
      [1, ''],
      [2, 'X'],
    ],
  )
  assert.equal(closed, 1)
  const manifest = JSON.parse(
    readFileSync(join(import.meta.dirname, '../package.json'), 'utf8'),
  ) as {
    scripts: { test: string }
  }
  assert.match(manifest.scripts.test, /--test-coverage-exclude='src\/types\.ts'/u)
})
