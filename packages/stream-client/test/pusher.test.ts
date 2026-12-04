import assert from 'node:assert/strict'
import { createHmac } from 'node:crypto'
import { test } from 'node:test'

import { StreamClient } from '../src/client.ts'
import { channelOf, pusherDriver, runtimeAuth } from '../src/pusher.ts'
import type { StreamEvent } from '../src/types.ts'
import { FakeSocket, FakeTimers, seqs, settle } from './support.ts'

const secret = 'app-secret-held-by-the-runtime-only'
const key = 'app-key'

/** The runtime's auth address: it signs socket_id:channel_name with the app secret for the run's caller. */
function runtime(calls: URLSearchParams[]): (url: string, init: RequestInit) => Promise<Response> {
  return (_url, init) => {
    const form = init.body as URLSearchParams
    calls.push(form)
    const text = `${form.get('socket_id') ?? ''}:${form.get('channel_name') ?? ''}`
    const signature = createHmac('sha256', secret).update(text).digest('hex')
    return Promise.resolve(Response.json({ auth: `${key}:${signature}` }))
  }
}

function event(seq: number, type = 'STEP_FINISHED'): unknown {
  return {
    event: 'baori.event',
    channel: channelOf('run-1'),
    data: JSON.stringify({ run: 'run-1', seq, type, body: { seq } }),
  }
}

// @obligation AC-78
void test('Pusher events duplicated and out of order show once each in seq order, auth signed by the runtime', async () => {
  const sockets: FakeSocket[] = []
  const calls: URLSearchParams[] = []
  const shown: StreamEvent[] = []
  const timers = new FakeTimers()
  const driver = pusherDriver({
    socket: (url) => {
      const socket = new FakeSocket(url)
      sockets.push(socket)
      return socket
    },
    url: `wss://soketi.example/app/${key}?protocol=7`,
    runId: 'run-1',
    auth: runtimeAuth('/api/streams/pusher/auth', runtime(calls)),
  })
  const client = new StreamClient({ driver, timers, onEvent: (e) => shown.push(e) })
  client.start()
  const socket = sockets[0]
  assert.ok(socket)
  socket.say({
    event: 'pusher:connection_established',
    data: JSON.stringify({ socket_id: '123.456' }),
  })
  await settle()
  const subscribe = socket.sent[0] as { event: string; data: { channel: string; auth: string } }
  const expected = createHmac('sha256', secret)
    .update(`123.456:${channelOf('run-1')}`)
    .digest('hex')
  assert.equal(subscribe.event, 'pusher:subscribe')
  assert.equal(subscribe.data.auth, `${key}:${expected}`)
  assert.equal(calls[0]?.get('channel_name'), 'private-run-run-1')
  assert.ok(!JSON.stringify(socket.sent).includes(secret))
  for (const seq of [2, 1, 2, 4, 3, 1, 5]) {
    socket.say(event(seq))
  }
  assert.deepEqual(seqs(shown), [1, 2, 3, 4, 5])
  assert.equal(client.lastSeq, 5)
})

void test('a ping is answered and counts as a heartbeat, a gap that never fills resumes with a replay', async () => {
  const sockets: FakeSocket[] = []
  const shown: StreamEvent[] = []
  const timers = new FakeTimers()
  const replayed: number[] = []
  const driver = pusherDriver({
    socket: (url) => {
      const socket = new FakeSocket(url)
      sockets.push(socket)
      return socket
    },
    url: 'wss://x',
    runId: 'run-1',
    auth: () => Promise.resolve('k:s'),
    replay: (from) => {
      replayed.push(from)
      return Promise.resolve([{ run: 'run-1', seq: 2, type: 'STEP_FINISHED', body: {} }])
    },
  })
  const client = new StreamClient({ driver, timers, onEvent: (e) => shown.push(e), gapMs: 50 })
  client.start()
  const first = sockets[0]
  assert.ok(first)
  first.say({ event: 'pusher:ping', data: {} })
  assert.deepEqual(first.sent[0], { event: 'pusher:pong', data: {} })
  first.say(event(1))
  first.say(event(3))
  first.say({
    event: 'baori.heartbeat',
    channel: channelOf('run-1'),
    data: '{"run":"run-1","type":"x"}',
  })
  first.say({ event: 'other', channel: 'private-run-other', data: '{}' })
  first.say({
    event: 'baori.event',
    channel: channelOf('run-1'),
    data: { run: 'run-1', type: 'model.text' },
  })
  timers.advance(50)
  timers.advance(1000)
  const second = sockets[1]
  assert.ok(first.closed && second)
  second.say({ event: 'pusher_internal:subscription_succeeded', channel: channelOf('run-1') })
  await settle()
  second.say(event(4, 'RUN_FINISHED'))
  assert.deepEqual(replayed, [2])
  assert.deepEqual(seqs(shown), [1, 2, 3, 4])
  assert.ok(client.done)
})

void test('a refused auth closes the socket, and the runtime auth says the refusal', async () => {
  const socket = new FakeSocket('wss://x')
  const driver = pusherDriver({
    socket: () => socket,
    url: 'wss://x',
    runId: 'r',
    auth: runtimeAuth('/auth', () => Promise.resolve(new Response('no', { status: 403 }))),
    activityTimeoutMs: 60_000,
  })
  assert.equal(driver.idleLimitMs, 90_000)
  driver.open(1, {
    event: () => undefined,
    text: () => undefined,
    heartbeat: () => undefined,
    closed: () => undefined,
  })
  socket.say({ event: 'pusher:connection_established', data: { socket_id: '1.2' } })
  await settle()
  assert.ok(socket.closed)
})
