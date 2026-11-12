import assert from 'node:assert/strict'
import { request } from 'node:http'
import { after, before, test } from 'node:test'

import { startFront, type Front } from '../src/worker/http-server.js'
import type { RunningWorker } from '../src/worker/index.js'
import { context, post, startShop } from './worker-support.js'

let worker: RunningWorker
let front: Front
let calls = 0

before(async () => {
  worker = await startShop()
  front = await startFront({
    host: '127.0.0.1',
    port: 0,
    isWrite: () => false,
    child: () => ({
      alive: () => true,
      call: () => {
        calls += 1
        return Promise.resolve({ kind: 'answer', fields: { result: true, stray: 1 } })
      },
    }),
  })
})

after(async () => {
  await front.close()
  await worker.stop()
})

interface Sent {
  readonly method?: string
  readonly path?: string
  readonly headers?: Record<string, string>
  readonly body?: string
}

const json = { 'content-type': 'application/json' }

function send({
  method = 'POST',
  path = '/condition',
  headers = json,
  body = '{}',
}: Sent): Promise<number> {
  return new Promise((resolve, reject) => {
    const req = request(
      { host: '127.0.0.1', port: front.port, method, path, headers },
      (response) => {
        response.resume()
        response.on('end', () => {
          resolve(response.statusCode ?? 0)
        })
      },
    )
    req.on('error', reject)
    req.end(body)
  })
}

const refused: readonly [string, Sent, number][] = [
  ['a Host that is not loopback', { headers: { ...json, host: 'evil.example' } }, 403],
  ['any Origin', { headers: { ...json, origin: 'http://127.0.0.1' } }, 403],
  ['no content type', { headers: {} }, 415],
  ['another content type', { headers: { 'content-type': 'text/plain' } }, 415],
  ['a body over 16 MiB', { body: `"${'x'.repeat(16 * 1024 * 1024)}"` }, 413],
  ['a body that is no object', { body: '[1]' }, 400],
  ['a body that is not JSON', { body: 'nope' }, 400],
  ['a body that is null', { body: 'null' }, 400],
  ['an unknown route', { path: '/nowhere' }, 404],
  ['the wrong method', { method: 'PUT' }, 404],
]

for (const [name, sent, status] of refused) {
  void test(`${name} gets a ${String(status)} and the child hears nothing`, async () => {
    const before = calls
    assert.equal(await send(sent), status)
    assert.equal(calls, before)
  })
}

void test('a charset on the JSON content type still reaches the child, with exactly the fields of the route', async () => {
  const before = calls
  const answered = await fetch(`http://127.0.0.1:${String(front.port)}/condition`, {
    method: 'POST',
    headers: { 'content-type': 'application/json; charset=utf-8' },
    body: '{}',
  })
  assert.deepEqual(await answered.json(), { result: true })
  assert.equal(calls, before + 1)
})

const keysOf = (fields: object): string[] => Object.keys(fields).sort()

void test('each route answers exactly its keys', async () => {
  const rows: [string, object, string[]][] = [
    ['/map', { path: 'lookups.order', context }, ['input', 'reads']],
    ['/condition', { path: 'ask', context }, ['result']],
    ['/execute', { path: 'lookups.order', input: { orderId: 'A' }, context }, ['output']],
    ['/execute', { path: 'told', context }, ['preview']],
    ['/fake', { path: 'sorted', input: { subject: 's' } }, ['cost', 'output']],
    ['/output', { path: '', context }, ['output']],
    ['/reconcile', { path: 'payOnce', operationId: 'known' }, ['outcome', 'output']],
  ]
  for (const [route, body, keys] of rows) {
    const raw = await post(worker, route, body)
    assert.equal(raw.status, 200)
    assert.deepEqual(keysOf(raw.json), keys, route)
  }
})

void test('a stated failure has nothing beside its error', async () => {
  const raw = await post(worker, '/map', { path: 'nowhere', context })
  assert.deepEqual(keysOf(raw.json), ['error'])
  assert.deepEqual(keysOf(raw.json.error as object), ['message', 'retryable'])
})

void test('no route answers a redirect', async () => {
  for (const route of ['/map', '/condition', '/execute', '/fake', '/output', '/reconcile']) {
    const raw = await post(worker, route, { path: 'nowhere', context })
    assert.ok(raw.status < 300 || raw.status >= 400, route)
  }
})

void test('an answer over 16 MiB from a read is a stated failure no try helps', async () => {
  const raw = await post(worker, '/execute', { path: 'bigRead', input: {}, context })
  assert.equal(raw.status, 200)
  assert.deepEqual(raw.json.error, {
    message: 'The answer of bigRead is over the 16 MiB the guard reads. Return less.',
    retryable: false,
  })
})

void test('an answer over 16 MiB from a write is an empty 500', async () => {
  const raw = await post(worker, '/execute', { path: 'bigWrite', input: {}, context })
  assert.equal(raw.status, 500)
  assert.equal(raw.text, '')
})

void test('a connection stays open longer than the 90 seconds the guard keeps it idle', async () => {
  const seconds = await new Promise<string | string[] | undefined>((resolve, reject) => {
    const req = request({ host: '127.0.0.1', port: front.port, path: '/health' }, (response) => {
      response.resume()
      resolve(response.headers['keep-alive'])
    })
    req.on('error', reject)
    req.end()
  })
  const timeout = Number(/timeout=(\d+)/.exec(String(seconds))?.[1])
  assert.ok(timeout > 90, String(seconds))
})

void test('health answers while the child is alive', async () => {
  const answered = await fetch(`${worker.url}/health`)
  assert.equal(answered.status, 200)
})

void test('a front with no child yet answers an empty 500', async () => {
  const early = await startFront({
    host: '127.0.0.1',
    port: 0,
    isWrite: () => false,
    child: () => {
      throw new Error('not ready')
    },
  })
  const answered = await fetch(`http://127.0.0.1:${String(early.port)}/health`)
  assert.equal(answered.status, 500)
  assert.equal(await answered.text(), '')
  await early.close()
})
