import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { digestOf, heldBytes, heldPerRun, HeldContexts } from '../src/worker/held/held-contexts.js'
import { startFront, type Front } from '../src/worker/http-server.js'
import type { Fields } from '../src/worker/messages.js'

// FR-18, INV-11, INV-12: the front holds a run's context once and lays each item call's own values over it.

let front: Front
const held = new HeldContexts()
const heard: Fields[] = []

before(async () => {
  front = await startFront({
    host: '127.0.0.1',
    port: 0,
    isWrite: () => false,
    held,
    child: () => ({
      alive: () => true,
      call: (_route, body) => {
        heard.push(body)
        return Promise.resolve({ kind: 'answer', fields: { result: true } })
      },
    }),
  })
})

after(async () => {
  await front.close()
})

async function post(route: string, body: unknown): Promise<{ status: number; json: unknown }> {
  const answered = await fetch(`http://127.0.0.1:${String(front.port)}${route}`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(body),
  })
  const text = await answered.text()
  return { status: answered.status, json: text === '' ? undefined : JSON.parse(text) }
}

const shared = { input: { n: 1 }, gather: { lines: ['a', 'b', 'c'] } }
const text = JSON.stringify(shared)
const digest = digestOf(text)

void test('AC-39: a held context is laid under each item call, and the child reads every earlier value', async () => {
  assert.deepEqual(await post('/context', { run: 'r1', digest, text }), {
    status: 200,
    json: { held: true },
  })
  const sent = { path: 'add', held: { run: 'r1', digest }, context: { item: 'b' } }
  assert.equal((await post('/condition', sent)).status, 200)
  assert.deepEqual(heard.at(-1), { path: 'add', context: { ...shared, item: 'b' } })
})

void test('AC-39: a call naming a context the front does not hold gets context-unknown and the child hears nothing', async () => {
  const before = heard.length
  const sent = { path: 'add', held: { run: 'r1', digest: 'f'.repeat(64) }, context: {} }
  assert.deepEqual(await post('/execute', sent), { status: 409, json: { contextUnknown: true } })
  assert.equal(heard.length, before)
})

void test('INV-12: a call never reads the context of another run', async () => {
  await post('/context', { run: 'r1', digest, text })
  const sent = { path: 'add', held: { run: 'r2', digest }, context: {} }
  assert.equal((await post('/map', sent)).status, 409)
})

void test('INV-11: a context whose text is not the bytes of its digest is refused in plain words', async () => {
  const refused = await post('/context', { run: 'r1', digest: digestOf('{}'), text })
  assert.equal(refused.status, 400)
  assert.match(
    JSON.stringify(refused.json),
    /The guard sends the full context on each call instead/,
  )
  for (const body of [
    { run: 'r1', digest },
    { run: '', digest, text },
    { run: 'r1', digest: digestOf('[1]'), text: '[1]' },
  ]) {
    assert.equal((await post('/context', body)).status, 400)
  }
  assert.equal(
    (await post('/context', { run: 'r1', digest: digestOf('nope'), text: 'nope' })).status,
    400,
  )
})

void test('INV-11: the drive end drops every context of that run and only that run', async () => {
  await post('/context', { run: 'r3', digest, text })
  await post('/context', { run: 'r4', digest, text })
  assert.deepEqual(await post('/context/drop', { run: 'r3' }), { status: 200, json: {} })
  assert.equal((await post('/context/drop', {})).status, 200)
  const named = (run: string): object => ({ path: 'add', held: { run, digest }, context: {} })
  assert.equal((await post('/condition', named('r3'))).status, 409)
  assert.equal((await post('/condition', named('r4'))).status, 200)
})

void test('a call naming no held context, or naming one in the wrong shape, reaches the child as it came', async () => {
  await post('/condition', { path: 'p', held: 'r1', context: { a: 1 } })
  assert.deepEqual(heard.at(-1), { path: 'p', held: 'r1', context: { a: 1 } })
})

void test('a held call whose own context is not an object gets the held one alone', () => {
  const contexts = new HeldContexts()
  assert.ok(contexts.hold({ run: 'r', digest, text }))
  assert.deepEqual(contexts.joined({ run: 'r', digest }, null), shared)
})

void test('INV-11: each run holds at most its bound, oldest first, and holding one again keeps one copy', () => {
  const contexts = new HeldContexts()
  const digests: string[] = []
  for (let i = 0; i <= heldPerRun; i += 1) {
    const one = JSON.stringify({ i })
    digests.push(digestOf(one))
    assert.ok(contexts.hold({ run: 'r', digest: digestOf(one), text: one }))
  }
  assert.ok(contexts.hold({ run: 'other', digest, text }))
  assert.ok(contexts.hold({ run: 'other', digest, text }))
  assert.equal(contexts.size, heldPerRun + 1)
  assert.equal(contexts.joined({ run: 'r', digest: digests[0] ?? '' }, {}), undefined)
  assert.deepEqual(contexts.joined({ run: 'r', digest: digests.at(-1) ?? '' }, {}), {
    i: heldPerRun,
  })
})

void test('INV-11: the front holds no more bytes than its bound, dropping the oldest first', () => {
  assert.equal(heldBytes, 128 * 1024 * 1024)
  const limit = 1000
  const contexts = new HeldContexts(limit)
  const big = JSON.stringify({ pad: 'x'.repeat(limit / 2) })
  const other = JSON.stringify({ pad: 'y'.repeat(limit / 2) })
  assert.ok(contexts.hold({ run: 'a', digest: digestOf(big), text: big }))
  assert.ok(contexts.hold({ run: 'b', digest: digestOf(other), text: other }))
  assert.equal(contexts.size, 1)
  assert.equal(contexts.joined({ run: 'a', digest: digestOf(big) }, {}), undefined)
  const over = JSON.stringify({ pad: 'z'.repeat(limit) })
  assert.equal(contexts.hold({ run: 'c', digest: digestOf(over), text: over }), false)
})

// 400 characters of three bytes each are 1,200 bytes, over the bound though under it in characters. Two texts of 610
// bytes each, under the bound in characters together, do not fit: the older one goes.
// @obligation INV-11
void test('INV-11: the byte bound counts UTF-8 bytes, so multi-byte text is measured by its bytes', () => {
  const limit = 1000
  const contexts = new HeldContexts(limit)
  const wide = JSON.stringify({ pad: '€'.repeat(400) })
  assert.ok(wide.length < limit && Buffer.byteLength(wide, 'utf8') > limit)
  assert.equal(contexts.hold({ run: 'a', digest: digestOf(wide), text: wide }), false)
  const first = JSON.stringify({ pad: '€'.repeat(200) })
  const second = JSON.stringify({ pad: 'é'.repeat(300) })
  assert.ok(contexts.hold({ run: 'a', digest: digestOf(first), text: first }))
  assert.ok(contexts.hold({ run: 'b', digest: digestOf(second), text: second }))
  assert.equal(contexts.size, 1)
  assert.equal(contexts.joined({ run: 'a', digest: digestOf(first) }, {}), undefined)
})
