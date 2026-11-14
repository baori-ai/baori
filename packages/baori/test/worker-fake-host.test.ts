import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { notJson } from '../src/worker/fakehost/json-value.js'
import { startWorker, type RunningWorker } from '../src/worker/index.js'
import { within } from './config-support.js'
import { deskFiles, type DeskTool } from './grant-support.js'
import { post } from './worker-support.js'

const shop = (members: string): string => `this.connection<{ ${members} }>('shop')`

const tools: DeskTool[] = [
  {
    name: 'Promised',
    connection: 'shop',
    body: `return { ok: ${shop('ping(): unknown')}.ping() instanceof Promise }`,
  },
  { name: 'Counts', connection: 'shop', body: `return ${shop('bump(): unknown')}.bump() as never` },
  { name: 'NotJson', connection: 'shop', body: `return ${shop('bad(): unknown')}.bad() as never` },
  {
    name: 'BadArgs',
    connection: 'shop',
    body: `return ${shop('ping(x: unknown): unknown')}.ping(() => 1) as never`,
  },
  {
    name: 'Missing',
    connection: 'shop',
    body: `return ${shop('gone?: () => unknown')}.gone === undefined ? { ok: true } : { ok: false }`,
  },
  { name: 'Throws', connection: 'shop', body: `return ${shop('boom(): unknown')}.boom() as never` },
]

const files = {
  ...deskFiles({ tools, grants: ['shop:read'] }),
  'app/fakes/shop.ts': [
    'let count = 0',
    'export const shop = {',
    '  ping: () => ({ ok: true }),',
    '  bump: async () => ({ ok: ++count > 1 }),',
    '  bad: () => ({ ok: () => true }),',
    "  boom: () => { throw new Error('the fake fell over') },",
    '}',
    '',
  ].join('\n'),
}

async function onDesk(work: (worker: RunningWorker) => Promise<void>): Promise<void> {
  await within(files, async (root) => {
    const { plan } = await compileWithWarnings({ root, agent: 'desk' })
    const worker = await startWorker({ root, plan, port: 0 })
    try {
      await work(worker)
    } finally {
      await worker.stop()
    }
  })
}

const run = async (worker: RunningWorker, path: string): Promise<Record<string, unknown>> =>
  (await post(worker, '/execute', { agent: 'desk', path, input: { orderId: 'A-1' }, context: {} }))
    .json

const failure = (answer: Record<string, unknown>): string =>
  String((answer.error as { message?: string } | undefined)?.message)

void test('AC-17: a fake member reached through this.connection(name) answers with a promise of JSON', async () => {
  await onDesk(async (worker) => {
    assert.deepEqual((await run(worker, 'promised')).output, { ok: true })
  })
})

void test('FR-9: the fake host holds fake state, so two calls in two children change the same fake', async () => {
  await onDesk(async (worker) => {
    assert.deepEqual((await run(worker, 'counts')).output, { ok: false })
    assert.deepEqual((await run(worker, 'counts')).output, { ok: true })
  })
})

void test('AC-17: a fake that returns a value that is not JSON fails the call with a clear sentence', async () => {
  await onDesk(async (worker) => {
    const said = failure(await run(worker, 'notjson'))
    assert.match(
      said,
      /The fake shop\.bad gave back a value that is not JSON: it holds a function\. Return plain data\./u,
    )
  })
})

void test('FR-9: arguments that are not JSON, a missing member and a throwing fake are each stated', async () => {
  await onDesk(async (worker) => {
    assert.match(
      failure(await run(worker, 'badargs')),
      /shop\.ping was given arguments that are not JSON/u,
    )
    assert.deepEqual((await run(worker, 'missing')).output, { ok: true })
    assert.match(
      failure(await run(worker, 'throws')),
      /The fake shop\.boom threw: the fake fell over/u,
    )
  })
})

void test('FR-9: the JSON check names what does not cross', () => {
  assert.equal(notJson({ a: [1, 'b', null, { c: true }], d: undefined }), undefined)
  assert.equal(notJson(Number.NaN), 'it holds NaN')
  assert.equal(notJson(1n), 'it holds a bigint')
  assert.equal(notJson([undefined]), 'it holds undefined in a list')
  assert.equal(notJson(new Date(0)), 'it holds a Date object')
  assert.equal(notJson(Object.create(null) as object), undefined)
  let deep: unknown = 1
  for (let level = 0; level < 70; level += 1) deep = [deep]
  assert.equal(notJson(deep), 'it nests deeper than 64 levels')
})
