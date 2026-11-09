import assert from 'node:assert/strict'
import { test } from 'node:test'

import { refuses } from './__fixtures__/compile.js'
import { compileDesk, type DeskTool } from './grant-support.js'

const refund: DeskTool = { name: 'IssueRefund', access: 'write', connection: 'shop' }
const lookup: DeskTool = { name: 'LookupPayment', connection: 'payments' }

void test('AC-4: a write tool on a connection granted read only stops the build, named', async () => {
  const message = await refuses(
    compileDesk({ tools: [refund], grants: ['shop:read'] }),
    'connection-not-granted',
  )
  assert.equal(
    message,
    'desk uses the tool issue-refund, which needs shop:write, but app/agents/desk/agent.yaml does not grant it. Add shop:write under connections:',
  )
})

void test('AC-4: after adding the write grant the same tool builds with no other change', async () => {
  const { plan } = await compileDesk({ tools: [refund], grants: ['shop:read', 'shop:write'] })
  assert.deepEqual(plan.connections, ['shop:read', 'shop:write'])
})

void test('AC-5: a read tool on a connection granted write only stops, as write does not cover read', async () => {
  const message = await refuses(
    compileDesk({ tools: [lookup], grants: ['payments:write'] }),
    'connection-not-granted',
  )
  assert.match(message, /needs payments:read/)
})

void test('AC-6: a granted connection no tool uses warns naming the agent and the grant', async () => {
  const tools: DeskTool[] = [{ name: 'LookupOrder', connection: 'shop' }]
  const { warnings } = await compileDesk({ tools, grants: ['shop:read', 'payments:write'] })
  assert.deepEqual(warnings, [
    {
      file: 'app/agents/desk/agent.yaml',
      message:
        'app/agents/desk/agent.yaml grants payments:write under connections:, and no tool of the desk plan uses it. Use it from a tool, or remove it.',
    },
  ])
})

const calls: readonly [string, DeskTool, RegExp][] = [
  [
    'another connection',
    { name: 'LookupOrder', connection: 'shop', body: "return this.connection('payments')" },
    /declares the connection shop but calls this\.connection\('payments'\)/,
  ],
  [
    'a name that is not a literal',
    {
      name: 'LookupOrder',
      connection: 'shop',
      body: "const n = 'shop'\n    return this.connection(n)",
    },
    /other than one string literal/,
  ],
  [
    'no declaration',
    { name: 'LookupOrder', body: "return this.connection('shop')" },
    /declares no connection/,
  ],
]

for (const [what, tool, sentence] of calls) {
  void test(`AC-7: a this.connection() call with ${what} stops the build naming the tool file`, async () => {
    const message = await refuses(
      compileDesk({ tools: [tool], grants: ['shop:read'] }),
      'connection-call',
    )
    assert.match(message, /^app\/tools\/LookupOrder\.ts /)
    assert.match(message, sentence)
  })
}

void test('a tool declaring a connection config/ does not declare stops naming the tool file', async () => {
  const tools: DeskTool[] = [{ name: 'LookupOrder', connection: 'ghost' }]
  const message = await refuses(
    compileDesk({ tools, grants: ['ghost:read'] }),
    'connection-undeclared',
  )
  assert.match(message, /^app\/tools\/LookupOrder\.ts declares the connection ghost/)
})

void test('a tool step carries its connection and an http connection gives its hosts', async () => {
  const connections = `{ carrier: { driver: 'http', hosts: ['api.carrier.example'] } }`
  const tools: DeskTool[] = [{ name: 'TrackParcel', connection: 'carrier' }]
  const { plan } = await compileDesk({ tools, grants: ['carrier:read'], connections })
  const step = plan.steps[0]
  assert.ok(step.kind === 'tool')
  assert.deepEqual(
    [step.connection, step.service, step.hosts],
    ['carrier', 'carrier', ['api.carrier.example']],
  )
})
