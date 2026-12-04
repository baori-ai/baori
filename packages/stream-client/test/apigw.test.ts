import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  runtimeTicket,
  websocketDriver,
  websocketIdleLimitMs,
  websocketMaxAgeMs,
} from '../src/apigw.ts'
import { StreamClient } from '../src/client.ts'
import type { StreamEvent } from '../src/types.ts'
import { FakeSocket, FakeTimers, seqs, settle } from './support.ts'

interface Subscribe {
  action: string
  runId: string
  ticket: string
  from: number
}

function message(seq: number): unknown {
  return { run: 'run-9', seq, type: 'STEP_FINISHED', body: { seq } }
}

/** Plays API Gateway and the runtime: heartbeats every 5 minutes, a close at 2 hours, a replay on each subscribe. */
async function connect(
  sockets: FakeSocket[],
  at: number,
): Promise<{ socket: FakeSocket; sub: Subscribe }> {
  const socket = sockets[at]
  assert.ok(socket)
  socket.onopen?.()
  await settle()
  return { socket, sub: socket.sent[0] as Subscribe }
}

// @obligation AC-79
void test('idle 10 minutes and the 2 hour limit: heartbeats keep it open, the reconnect resumes with no gap', async () => {
  const sockets: FakeSocket[] = []
  const shown: StreamEvent[] = []
  const timers = new FakeTimers()
  const tickets: string[] = []
  const driver = websocketDriver({
    socket: (url) => {
      const socket = new FakeSocket(url)
      sockets.push(socket)
      return socket
    },
    url: 'wss://abc.execute-api.eu-west-1.amazonaws.com/live',
    runId: 'run-9',
    ticket: runtimeTicket('/api/streams/websocket/ticket', 'run-9', (_url, init) => {
      tickets.push(init.body as string)
      return Promise.resolve(Response.json({ runId: 'run-9', expires: 1, ticket: 'signed' }))
    }),
  })
  const client = new StreamClient({ driver, timers, onEvent: (e) => shown.push(e) })
  client.start()
  const first = await connect(sockets, 0)
  assert.deepEqual(first.sub, {
    action: 'subscribe',
    runId: 'run-9',
    expires: 1,
    ticket: 'signed',
    from: 1,
  })
  ;[1, 2, 3].forEach((seq) => {
    first.socket.say(message(seq))
  })
  for (let minute = 5; minute * 60_000 < websocketMaxAgeMs; minute += 5) {
    timers.advance(5 * 60_000)
    first.socket.say({ run: 'run-9', type: 'heartbeat' })
  }
  assert.equal(sockets.length, 1, 'heartbeats under 10 minutes kept the one connection open')
  assert.ok(websocketIdleLimitMs > 5 * 60_000)
  first.socket.drop()
  timers.advance(1000)
  const second = await connect(sockets, 1)
  assert.equal(second.sub.from, 4)
  ;[3, 4, 5].forEach((seq) => {
    second.socket.say(message(seq))
  })
  assert.deepEqual(seqs(shown), [1, 2, 3, 4, 5])
  assert.equal(tickets.length, 2)
})

void test('a quiet connection past the idle limit reconnects, and a refused ticket closes the socket', async () => {
  const sockets: FakeSocket[] = []
  const timers = new FakeTimers()
  const texts: unknown[] = []
  const driver = websocketDriver({
    socket: (url) => {
      const socket = new FakeSocket(url)
      sockets.push(socket)
      return socket
    },
    url: 'wss://x',
    runId: 'run-9',
    ticket: runtimeTicket('/t', 'run-9', () => Promise.resolve(new Response('', { status: 403 }))),
  })
  const client = new StreamClient({
    driver,
    timers,
    onEvent: () => undefined,
    onText: (b) => texts.push(b),
  })
  client.start()
  const first = await connect(sockets, 0)
  assert.ok(first.socket.closed)
  first.socket.say({ run: 'run-9', type: 'model.text', body: { batch: ['a', 'b'] } })
  first.socket.say({ run: 'other', seq: 1, type: 'STEP_FINISHED' })
  assert.deepEqual(texts, [{ batch: ['a', 'b'] }])
  timers.advance(websocketIdleLimitMs + 1000)
  assert.equal(sockets.length, 2)
  client.stop()
  timers.advance(websocketIdleLimitMs * 2)
  assert.equal(sockets.length, 2)
})
