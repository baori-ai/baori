import assert from 'node:assert/strict'
import { Socket } from 'node:net'
import { test } from 'node:test'

import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { resolveConnection } from '../src/connections/resolve.js'
import { useFakes } from '../src/worker/sealed/connections.js'
import { startWorker } from '../src/worker/index.js'
import { within } from './config-support.js'
import { deskFiles, type DeskTool } from './grant-support.js'
import { post } from './worker-support.js'

const tools: DeskTool[] = [
  {
    name: 'LookupOrder',
    connection: 'shop',
    body: "return this.connection<{ ok(): { ok: boolean } }>('shop').ok()",
  },
  { name: 'PeekEnv', body: 'return { ok: process.env.SENTINEL_TOOL_ENV !== undefined }' },
  {
    name: 'TrackParcel',
    connection: 'carrier',
    body: "return this.connection<{ ok: boolean }>('carrier')",
  },
]
const files = {
  ...deskFiles({
    tools,
    grants: ['shop:read', 'carrier:read'],
    connections: `{ shop: { driver: 'fakes' }, carrier: { driver: 'http', hosts: ['api.carrier.example'] } }`,
  }),
  'app/fakes/shop.ts': 'export const shop = { ok: () => ({ ok: true }) }\n',
}

async function executed(path: string): Promise<Record<string, unknown>> {
  return within(files, async (root) => {
    const { plan } = await compileWithWarnings({ root, agent: 'desk' })
    const worker = await startWorker({ root, plan, port: 0 })
    try {
      const raw = await post(worker, '/execute', {
        agent: 'desk',
        path,
        input: { orderId: 'A-1' },
        context: {},
      })
      return raw.json
    } finally {
      await worker.stop()
    }
  })
}

void test('this.connection() on a fakes connection reaches the export of app/fakes/<name>.ts', async () => {
  const answer = await executed('lookuporder')
  assert.deepEqual(answer.output, { ok: true })
})

void test('AC-28: a tool reading process.env in the sealed child sees no environment value', async () => {
  process.env.SENTINEL_TOOL_ENV = 'sentinel-tool-value'
  try {
    assert.deepEqual((await executed('peekenv')).output, { ok: false })
  } finally {
    Reflect.deleteProperty(process.env, 'SENTINEL_TOOL_ENV')
  }
})

void test('AC-10: an http connection with no fake is a stated refusal on fakes, never a request', async () => {
  const answer = await executed('trackparcel')
  const message = String((answer.error as { message?: string } | undefined)?.message)
  assert.match(message, /this\.connection\('carrier'\) has no fake in app\/fakes\/carrier\.ts/)
})

void test('AC-10: resolving an http connection on fakes opens no socket', () => {
  const opened: unknown[] = []
  const connect = Reflect.get(Socket.prototype, 'connect') as (...args: unknown[]) => Socket
  Reflect.set(Socket.prototype, 'connect', function (this: Socket, ...args: unknown[]) {
    opened.push(args)
    return connect.apply(this, args)
  })
  useFakes(new Map([['shop', {}]]))
  try {
    assert.throws(() => resolveConnection('carrier'), { code: 'connection-unreachable' })
    assert.deepEqual(resolveConnection('shop'), {})
  } finally {
    Reflect.set(Socket.prototype, 'connect', connect)
    useFakes(new Map())
  }
  assert.deepEqual(opened, [])
})
