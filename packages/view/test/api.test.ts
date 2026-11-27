import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { createApi, guardApi, isRefusal, LOCAL_DEVELOPER, NO_ANSWER } from '../src/data/api.js'
import { packageRoot } from './bundle-support.js'

interface Call {
  readonly url: string
  readonly init?: RequestInit
}

const answering = (body: object, status = 200) => {
  const calls: Call[] = []
  const api = createApi((url, init) => {
    calls.push({ url, ...(init === undefined ? {} : { init }) })
    return Promise.resolve(new Response(JSON.stringify(body), { status }))
  })
  return { api, calls }
}

const posted = (call: Call | undefined): unknown => JSON.parse(call?.init?.body as string)

void test('AC-33: the only writes are the run start, the answer and the settlement', async () => {
  const { api, calls } = answering({ runs: [], approvals: [], parked: [], runId: 'r' })
  await api.agents()
  await api.agent('refund')
  await api.runs()
  await api.run('r')
  await api.approvals()
  await api.parked()
  await api.start('refund', { id: 1 })
  await api.answer('a', { decision: 'approved', revision: 2, change: { amount: 120 }, by: 'sara' })
  await api.settle('r', { operationId: 'op', happened: true })
  const writes = calls.filter(({ init }) => init?.method === 'POST').map(({ url }) => url)
  assert.deepEqual(writes, ['/api/runs', '/api/approvals/a', '/api/parked/r'])
  const source = readFileSync(join(packageRoot, 'src/data/api.ts'), 'utf8')
  assert.doesNotMatch(source, /api\/reload|api\/events|api\/outbox/)
})

void test('FR-40, FR-1: an answer sends the revision, the name the person typed and the channel', async () => {
  const { api, calls } = answering({})
  await api.answer('a', { decision: 'approved', revision: 2, change: { amount: 120 }, by: 'sara' })
  assert.deepEqual(posted(calls[0]), {
    decision: 'approved',
    revision: 2,
    change: { amount: 120 },
    by: 'sara',
    via: 'view',
  })
  const headers = calls[0]?.init?.headers as Record<string, string>
  assert.equal(headers['content-type'], 'application/json')
})

void test('FR-46: a settlement sends its operation, what happened and the fixed name', async () => {
  const { api, calls } = answering({})
  await api.settle('r', { operationId: 'op', happened: false })
  assert.deepEqual(posted(calls[0]), { operationId: 'op', happened: false, by: LOCAL_DEVELOPER })
})

void test('FR-41: a refusal is the guard own sentence', async () => {
  const { api } = answering({ error: 'a change must keep a number' }, 400)
  await assert.rejects(api.answer('a', { decision: 'approved', revision: 1, by: 'sara' }), {
    message: 'a change must keep a number',
  })
})

void test('AC-24: only a 4xx is the guard refusing this answer', async () => {
  const of = async (status: number): Promise<unknown> =>
    answering({ error: 'no' }, status)
      .api.answer('a', { decision: 'approved', revision: 1, by: 'sara' })
      .catch((error: unknown) => error)
  assert.equal(isRefusal(await of(400)), true)
  assert.equal(isRefusal(await of(409)), true)
  assert.equal(isRefusal(await of(500)), false)
  assert.equal(isRefusal(new Error(NO_ANSWER)), false)
})

void test('FR-53: a refusal with no sentence, and a guard gone, each read as one plain sentence', async () => {
  const empty = createApi(() => Promise.resolve(new Response('not json', { status: 500 })))
  await assert.rejects(empty.runs(), /answered 500 and gave no sentence/)
  const blank = answering({}, 500)
  await assert.rejects(blank.api.runs(), /answered 500 and gave no sentence/)
  const gone = createApi(() => Promise.reject(new Error('down')))
  await assert.rejects(gone.agents(), { message: NO_ANSWER })
})

void test('FR-23: names are escaped in a path', async () => {
  const { api, calls } = answering({ runs: [] })
  await api.agent('a/b')
  assert.equal(calls[0]?.url, '/api/agents/a%2Fb')
})

void test('FR-23: the guard api goes through the fetch of the page', async () => {
  const held = globalThis.fetch
  globalThis.fetch = () => Promise.resolve(new Response('{"runs":[]}'))
  try {
    assert.deepEqual(await guardApi().runs(), [])
  } finally {
    globalThis.fetch = held
  }
})

// @obligation AC-39
void test('AC-39: a guard with no saved step test results gives no feed, a saved list gives the list', async () => {
  assert.equal(await answering({}).api.stepTests(), undefined)
  const results = [{ step: 'classify', passed: 1, failed: 0 }]
  assert.deepEqual(await answering({ results }).api.stepTests(), results)
})
